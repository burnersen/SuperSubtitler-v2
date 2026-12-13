// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only
//
// ssv2-engine: the small program between SuperSubtitler-v2 and whisper.cpp.
// It is built together with whisper.cpp by .github/workflows/engine.yml and
// gives exactly what the Go side needs, as one JSON document on stdout:
//
//   ssv2-engine detect     --model M --audio A [--threads N] [--offsets 0,30000,...]
//   ssv2-engine transcribe --model M --audio A [--language L|auto] [--translate]
//                          [--vad-model V] [--vad-threshold T] [--vad-pad MS]
//                          [--threads N] [--beam N] [--prompt TEXT] [--no-gpu]
//                          [--dtw turbo|large-v3|small] [--other-languages]
//
// A is raw 16 kHz mono float32 (FFmpeg: -f f32le). With the silence filter
// the engine finds the speech itself and hears it in windows of up to 30
// seconds of the original audio, so every time is on the original timeline
// as it is: whisper.cpp's own filter glues the speech together and maps the
// times back by stretching, which puts words into the silence. With --dtw
// every token also gets "td", its time from the attention of the model
// (whisper.cpp's DTW), far closer to the moment it is spoken than the
// timestamp tokens. Progress goes to stderr as lines "progress N";
// whisper.cpp's own messages also go to stderr.

#include "whisper.h"
#include "ggml-backend.h"

#include <algorithm>
#include <chrono>
#include <cstdio>
#include <cmath>
#include <cstdlib>
#include <cstring>
#include <map>
#include <string>
#include <thread>
#include <vector>

namespace {

struct Args {
    std::string cmd, model, audio, language = "auto", vad_model, prompt, offsets, dtw;
    bool translate = false, no_gpu = false, other_languages = false;
    float vad_threshold = 0.5f;
    int vad_pad = 200, threads = 0, beam = 5;
};

[[noreturn]] void fail(const std::string & msg, int code = 2) {
    std::fprintf(stderr, "ssv2-engine: %s\n", msg.c_str());
    std::exit(code);
}

Args parse(int argc, char ** argv) {
    if (argc < 2) fail("usage: ssv2-engine detect|transcribe|version --model M --audio A ...");
    Args a;
    a.cmd = argv[1];
    for (int i = 2; i < argc; i++) {
        std::string k = argv[i];
        auto next = [&]() -> std::string {
            if (i + 1 >= argc) fail("missing value for " + k);
            return argv[++i];
        };
        if (k == "--model") a.model = next();
        else if (k == "--audio") a.audio = next();
        else if (k == "--language") a.language = next();
        else if (k == "--translate") a.translate = true;
        else if (k == "--vad-model") a.vad_model = next();
        else if (k == "--vad-threshold") a.vad_threshold = std::stof(next());
        else if (k == "--vad-pad") a.vad_pad = std::stoi(next());
        else if (k == "--threads") a.threads = std::stoi(next());
        else if (k == "--beam") a.beam = std::stoi(next());
        else if (k == "--prompt") a.prompt = next();
        else if (k == "--offsets") a.offsets = next();
        else if (k == "--no-gpu") a.no_gpu = true;
        else if (k == "--other-languages") a.other_languages = true;
        else if (k == "--dtw") a.dtw = next();
        else fail("unknown argument " + k);
    }
    if (a.threads <= 0) {
        a.threads = (int) std::thread::hardware_concurrency();
        if (a.threads <= 0) a.threads = 4;
    }
    return a;
}

std::vector<float> read_audio(const std::string & path) {
    FILE * f = std::fopen(path.c_str(), "rb");
    if (!f) fail("cannot open " + path, 3);
    std::vector<float> pcm;
    float buf[65536];
    size_t n;
    while ((n = std::fread(buf, sizeof(float), 65536, f)) > 0) pcm.insert(pcm.end(), buf, buf + n);
    std::fclose(f);
    return pcm;
}

void json_str(std::string & out, const char * s) {
    out += '"';
    for (const unsigned char * p = (const unsigned char *) s; *p; p++) {
        switch (*p) {
            case '"': out += "\\\""; break;
            case '\\': out += "\\\\"; break;
            case '\n': out += "\\n"; break;
            case '\r': out += "\\r"; break;
            case '\t': out += "\\t"; break;
            default:
                if (*p < 0x20) {
                    char e[8];
                    std::snprintf(e, sizeof e, "\\u%04x", *p);
                    out += e;
                } else {
                    out += (char) *p; // UTF-8 passes through; broken bytes are cleaned up by Go
                }
        }
    }
    out += '"';
}

whisper_context * load(const Args & a) {
    ggml_backend_load_all();
    whisper_context_params cp = whisper_context_default_params();
    cp.use_gpu = !a.no_gpu;
    if (!a.dtw.empty()) {
        static const std::map<std::string, whisper_alignment_heads_preset> presets = {
            {"turbo", WHISPER_AHEADS_LARGE_V3_TURBO}, {"large-v3", WHISPER_AHEADS_LARGE_V3},
            {"small", WHISPER_AHEADS_SMALL}, {"small.en", WHISPER_AHEADS_SMALL_EN},
            {"medium", WHISPER_AHEADS_MEDIUM}, {"base", WHISPER_AHEADS_BASE}, {"tiny", WHISPER_AHEADS_TINY},
        };
        auto it = presets.find(a.dtw);
        if (it == presets.end()) fail("unknown --dtw " + a.dtw);
        cp.dtw_token_timestamps = true;
        cp.dtw_aheads_preset = it->second;
        cp.flash_attn = false; // DTW needs the attention weights
    }
    whisper_context * ctx = whisper_init_from_file_with_params(a.model.c_str(), cp);
    if (!ctx) fail("cannot load the model " + a.model, 4);
    return ctx;
}

// detect: the language of the first 30 seconds at every offset, with the
// probability of the five most likely ones.
int detect(const Args & a) {
    whisper_context * ctx = load(a);
    std::vector<float> pcm = read_audio(a.audio);
    if (whisper_pcm_to_mel(ctx, pcm.data(), (int) pcm.size(), a.threads) != 0) fail("cannot compute the spectrogram", 5);
    std::vector<int> offsets;
    if (a.offsets.empty()) offsets.push_back(0);
    for (size_t s = 0; s < a.offsets.size();) {
        size_t e = a.offsets.find(',', s);
        if (e == std::string::npos) e = a.offsets.size();
        offsets.push_back(std::stoi(a.offsets.substr(s, e - s)));
        s = e + 1;
    }
    const int n_lang = whisper_lang_max_id() + 1;
    std::string out = "{\"windows\":[";
    for (size_t w = 0; w < offsets.size(); w++) {
        std::vector<float> probs(n_lang, 0.0f);
        int id = whisper_lang_auto_detect(ctx, offsets[w], a.threads, probs.data());
        if (w) out += ',';
        out += "{\"offset_ms\":" + std::to_string(offsets[w]) + ",\"probs\":{";
        if (id >= 0) {
            std::vector<std::pair<float, int>> top;
            for (int i = 0; i < n_lang; i++) top.push_back({probs[i], i});
            std::partial_sort(top.begin(), top.begin() + 5, top.end(), [](auto & x, auto & y) { return x.first > y.first; });
            for (int i = 0; i < 5; i++) {
                if (i) out += ',';
                json_str(out, whisper_lang_str(top[i].second));
                out += ':' + std::to_string(top[i].first);
            }
        }
        out += "}}";
    }
    out += "]}\n";
    std::fputs(out.c_str(), stdout);
    whisper_free(ctx);
    return 0;
}

// Progress over all windows: each window reports 0..100 of its own part.
struct Progress {
    double done = 0, part = 1; // share of the whole audio before and in this window
    int last = -1;
};

// alive says "still working" during steps that report no progress (the
// language checks): the program stops an engine that stays silent too long.
// At most every 10 s, as the progress the program already has.
Progress * g_progress = nullptr;
void alive() {
    static auto last = std::chrono::steady_clock::now();
    const auto now = std::chrono::steady_clock::now();
    if (now - last < std::chrono::seconds(10)) return;
    last = now;
    std::fprintf(stderr, "progress %d\n", g_progress ? std::max(0, std::min(g_progress->last, 100)) : 0);
    std::fflush(stderr);
}

void on_progress(whisper_context *, whisper_state *, int progress, void * user) {
    auto * pr = (Progress *) user;
    int all = (int) (100 * (pr->done + pr->part * progress / 100.0));
    if (all == pr->last) return;
    pr->last = all;
    std::fprintf(stderr, "progress %d\n", std::min(all, 100));
    std::fflush(stderr);
}

constexpr int kRate = 16000;
constexpr int kLeadIn = kRate / 5; // 200 ms of silence before every window
constexpr float kMaybeOther = 0.3f; // share of other languages that makes a piece worth a closer look

// detect_speech runs the silence filter once, in samples.
std::vector<std::pair<int, int>> detect_speech(whisper_vad_context * v, const Args & a, float threshold, const std::vector<float> & pcm) {
    whisper_vad_params vp = whisper_vad_default_params();
    vp.threshold = threshold;
    // As faster-whisper (SuperSubtitler 1): 0.4 s around speech at least,
    // and a speech ends only after 2 s of silence, so a pause for breath
    // never cuts a sentence or loses a soft first word.
    vp.speech_pad_ms = std::max(a.vad_pad, 400);
    vp.min_silence_duration_ms = 2000;
    vp.min_speech_duration_ms = 0;
    whisper_vad_segments * segs = whisper_vad_segments_from_samples(v, vp, pcm.data(), (int) pcm.size());
    if (!segs) fail("the silence filter failed", 6);
    std::vector<std::pair<int, int>> out;
    for (int i = 0; i < whisper_vad_segments_n_segments(segs); i++) {
        // centiseconds to samples
        int s0 = (int) (whisper_vad_segments_get_segment_t0(segs, i) * kRate / 100);
        int s1 = (int) (whisper_vad_segments_get_segment_t1(segs, i) * kRate / 100);
        s0 = std::min(std::max(s0, 0), (int) pcm.size());
        s1 = std::min(std::max(s1, s0), (int) pcm.size());
        if (s1 > s0) out.push_back({s0, s1});
    }
    whisper_vad_free_segments(segs);
    return out;
}

// into_sound moves the start of every speech part back over the sound
// right before it, up to 10 s: the filter hears a voice under music or
// noise only late or not at all (a host talking over the intro music was
// found 7 s late), while the model hears it well. Real silence stops it,
// so quiet pauses stay out.
void into_sound(std::vector<std::pair<int, int>> & sp, const std::vector<float> & pcm) {
    const int block = kRate / 2, most = 10 * kRate;
    const double quiet = 0.01; // RMS, about -40 dBFS: silence and room tone are below
    auto loud = [&](int b0) {
        double sum = 0;
        for (int i = b0; i < b0 + block; i++) sum += (double) pcm[i] * pcm[i];
        return std::sqrt(sum / block) >= quiet;
    };
    int floor = 0;
    for (auto & p : sp) {
        const int limit = std::max(floor, p.first - most);
        int s = p.first;
        while (s - block >= limit && loud(s - block)) s -= block;
        p.first = s;
        floor = p.second;
    }
}

// speech finds the speech in the audio. When the filter hears almost none
// (loud music or noise under the voices), it listens again less strictly,
// and if that finds little too, all of the audio counts as speech: better
// a slower run than a film without subtitles.
std::vector<std::pair<int, int>> speech(const Args & a, const std::vector<float> & pcm) {
    whisper_vad_context_params vcp = whisper_vad_default_context_params();
    vcp.n_threads = a.threads;
    vcp.use_gpu = false; // small; the processor is quick enough and always there
    whisper_vad_context * v = whisper_vad_init_from_file_with_params(a.vad_model.c_str(), vcp);
    if (!v) fail("cannot load the silence filter " + a.vad_model, 4);
    auto share = [&](const std::vector<std::pair<int, int>> & sp) {
        double n = 0;
        for (const auto & p : sp) n += p.second - p.first;
        return pcm.empty() ? 1.0 : n / pcm.size();
    };
    const double enough = 0.10; // a film where under a tenth is speech is rare
    const bool long_audio = pcm.size() >= (size_t) 30 * kRate; // a short clip may well be mostly silence
    std::vector<std::pair<int, int>> sp = detect_speech(v, a, a.vad_threshold, pcm);
    if (long_audio && share(sp) < enough && a.vad_threshold > 0.2f) {
        std::fprintf(stderr, "ssv2-engine: little speech found (%.0f %%), listening again less strictly\n", share(sp) * 100);
        sp = detect_speech(v, a, 0.2f, pcm);
    }
    whisper_vad_free(v);
    into_sound(sp, pcm);
    if (long_audio && share(sp) < enough) {
        std::fprintf(stderr, "ssv2-engine: still little speech found (%.0f %%), hearing all of the audio\n", share(sp) * 100);
        sp.assign(1, {0, (int) pcm.size()});
    }
    return sp;
}

// windows groups the speech into pieces of the original audio of at most
// 30 seconds (what the model hears at once); a longer speech is cut in its
// quietest moment near the end of a piece. Each
// piece starts a little earlier than the filter heard speech (1 s, and at
// the very start of the audio when the first speech is in its first 30 s):
// a soft first word under music or noise is easily missed by the filter.
// quiet_cut finds the quietest moment between lo and hi (samples): a long
// speech is cut there, in a pause, and not in the middle of a sentence,
// which the model then often drops at the end of the first piece.
int quiet_cut(const std::vector<float> & pcm, int lo, int hi) {
    const int frame = kRate / 5;
    int best = hi;
    double best_e = -1;
    for (int f = std::max(lo, 0); f + frame <= hi; f += frame / 2) {
        double e = 0;
        for (int i = f; i < f + frame; i++) e += (double) pcm[i] * pcm[i];
        if (best_e < 0 || e < best_e) best_e = e, best = f + frame / 2;
    }
    return best;
}

std::vector<std::pair<int, int>> windows(const std::vector<std::pair<int, int>> & sp, const std::vector<float> & pcm) {
    const int n_samples = (int) pcm.size();
    const int max_len = 30 * kRate - kLeadIn, lead = kRate * 3 / 2, tail = kRate / 2; // with the lead-in one pass of the model
    const int search = 8 * kRate; // a cut is looked for in the last 8 s of a piece
    std::vector<std::pair<int, int>> out;
    for (const auto & piece : sp) {
        const int s0 = piece.first, s1 = piece.second;
        for (int s = s0, e = 0; s < s1; s = e) {
            e = std::min(s1, s + max_len);
            if (e < s1) e = quiet_cut(pcm, e - search, e);
            if (!out.empty() && e - out.back().first <= max_len) {
                out.back().second = e;
            } else {
                out.push_back({s, e});
            }
        }
    }
    for (size_t i = 0; i < out.size(); i++) {
        const int floor = i == 0 ? 0 : out[i - 1].second;
        int start = std::max(floor, out[i].first - lead);
        // The film's very start only when the speech starts there: a first
        // window that begins with long music or noise makes the model skip
        // the first words.
        if (i == 0 && out[i].first <= lead) start = 0;
        out[i].first = std::max(start, out[i].second - max_len);
        const int ceil = i + 1 < out.size() ? out[i + 1].first : n_samples;
        out[i].second = std::min({ceil, out[i].second + tail, out[i].first + max_len});
    }
    return out;
}

void hex(std::string & out, const char * text) {
    // As hex: a token may end in the middle of a UTF-8 character
    // (Chinese, Japanese), which no JSON string can carry.
    for (const unsigned char * c = (const unsigned char *) text; *c; c++) {
        char h[3];
        std::snprintf(h, sizeof h, "%02x", *c);
        out += h;
    }
}

// maybe_other tells whether the model may hear another language than
// main in the piece it just wrote down (a song in English in a German
// film): one step of the decoder on the piece it heard last, as
// whisper.cpp detects a language, without hearing the piece again. Only a
// hint: a piece that is partly in another language has it well below 0.5,
// so foreign() then checks every part of the piece alone.
bool maybe_other(whisper_context * ctx, int main_id, int threads) {
    whisper_token sot = whisper_token_sot(ctx);
    if (whisper_decode(ctx, &sot, 1, 0, threads) != 0) return false;
    const float * logits = whisper_get_logits(ctx);
    float max = -1e30f;
    for (int l = 0; l <= whisper_lang_max_id(); l++) max = std::max(max, logits[whisper_token_lang(ctx, l)]);
    double sum = 0, other = 0;
    for (int l = 0; l <= whisper_lang_max_id(); l++) {
        const double e = std::exp(logits[whisper_token_lang(ctx, l)] - max);
        sum += e;
        if (l != main_id) other = std::max(other, e);
    }
    return other / sum >= kMaybeOther;
}

// clamp64 is std::clamp, which whisper.cpp's examples (C++11) do not have.
int64_t clamp64(int64_t v, int64_t lo, int64_t hi) {
    return v < lo ? lo : (v > hi ? hi : v);
}

// Seg is one written down segment as JSON, with its times in ms.
struct Seg {
    int64_t t0, t1;
    std::string json;
};

// segments gives the result of one window; offset in ms.
std::vector<Seg> segments(whisper_context * ctx, int64_t offset, bool dtw, const char * lang) {
    const int n = whisper_full_n_segments(ctx);
    const whisper_token eot = whisper_token_eot(ctx);
    std::vector<Seg> all;
    for (int i = 0; i < n; i++) {
        all.push_back({offset + whisper_full_get_segment_t0(ctx, i) * 10, offset + whisper_full_get_segment_t1(ctx, i) * 10, ""});
        std::string & out = all.back().json;
        out += "{\"t0\":" + std::to_string(offset + whisper_full_get_segment_t0(ctx, i) * 10) +
               ",\"t1\":" + std::to_string(offset + whisper_full_get_segment_t1(ctx, i) * 10) +
               ",\"no_speech\":" + std::to_string(whisper_full_get_segment_no_speech_prob(ctx, i));
        if (lang) out += std::string(",\"lang\":\"") + lang + "\"";
        out += ",\"text\":";
        json_str(out, whisper_full_get_segment_text(ctx, i));
        out += ",\"tokens\":[";
        const int nt = whisper_full_n_tokens(ctx, i);
        bool first = true;
        for (int j = 0; j < nt; j++) {
            whisper_token_data d = whisper_full_get_token_data(ctx, i, j);
            if (d.id >= eot) continue; // special tokens: timestamps, start, end
            if (!first) out += ',';
            first = false;
            out += "{\"t0\":" + std::to_string(offset + whisper_full_get_token_t0(ctx, i, j) * 10) +
                   ",\"t1\":" + std::to_string(offset + whisper_full_get_token_t1(ctx, i, j) * 10);
            if (dtw && d.t_dtw >= 0) out += ",\"td\":" + std::to_string(offset + d.t_dtw * 10);
            out += ",\"p\":" + std::to_string(d.p) + ",\"hex\":\"";
            hex(out, whisper_full_get_token_text(ctx, i, j));
            out += "\"}";
        }
        out += "]}";
    }
    return all;
}

// Run is a part in another language: from t0 to t1 (ms), lang its id.
struct Run {
    int64_t t0, t1;
    int lang;
};

// foreign finds the parts of buf (its sample 0 at offset ms) between
// from and to (ms) that are in another language than main: every written
// down segment and every gap between them (a song the model did not write
// down in main at all) is heard alone. A segment under a second takes its
// neighbour's language; a gap needs the other language clearly (music
// without words must not become a "song").
std::vector<Run> foreign(whisper_context * ctx, const std::vector<float> & buf, int64_t offset, const std::vector<Seg> & heard,
                         int64_t from, int64_t to, int main_id, int threads) {
    struct Span {
        int64_t t0, t1;
        bool gap;
        int lang; // -1 unknown, main_id or another
    };
    std::vector<Span> spans;
    auto add_gap = [&](int64_t t0, int64_t t1) {
        for (int64_t t = t0; t1 - t >= 1000; t += 10000) spans.push_back({t, std::min(t1, t + 10000), true, -1});
    };
    int64_t t = from;
    for (const auto & g : heard) {
        if (g.t1 <= from || g.t0 >= to) continue;
        add_gap(t, g.t0);
        spans.push_back({std::max(g.t0, from), std::min(g.t1, to), false, -1});
        t = std::max(t, g.t1);
    }
    add_gap(t, to);

    std::vector<float> probs(whisper_lang_max_id() + 1);
    for (auto & sp : spans) {
        alive();
        const int b0 = (int) clamp64((sp.t0 - offset) * kRate / 1000, 0, (int64_t) buf.size());
        const int b1 = (int) clamp64((sp.t1 - offset) * kRate / 1000, 0, (int64_t) buf.size());
        if (b1 - b0 < kRate) continue;
        if (whisper_pcm_to_mel(ctx, buf.data() + b0, b1 - b0, threads) != 0) continue;
        const int best = whisper_lang_auto_detect(ctx, 0, threads, probs.data());
        if (best < 0) continue;
        const bool other = best != main_id && probs[best] > probs[main_id] && probs[best] >= (sp.gap ? 0.7f : 0.5f);
        sp.lang = other ? best : main_id;
    }
    for (size_t i = 1; i < spans.size(); i++) if (spans[i].lang < 0 && !spans[i].gap) spans[i].lang = spans[i - 1].lang;
    for (size_t i = spans.size(); i-- > 1;) if (spans[i - 1].lang < 0 && !spans[i - 1].gap) spans[i - 1].lang = spans[i].lang;

    std::vector<Run> runs;
    for (const auto & sp : spans) {
        if (sp.lang < 0 || sp.lang == main_id) continue;
        if (!runs.empty() && runs.back().lang == sp.lang && sp.t0 - runs.back().t1 <= 2000) runs.back().t1 = sp.t1;
        else runs.push_back({sp.t0, sp.t1, sp.lang});
    }
    return runs;
}

// rehear writes the runs down again in their languages and puts them in
// place of what was written in main there (a segment whose middle lies in
// a run). The other segments stay as they are.
std::vector<Seg> rehear(whisper_context * ctx, const whisper_full_params & p, const std::vector<float> & buf, int64_t offset,
                        std::vector<Seg> heard, const std::vector<Run> & runs, bool dtw) {
    std::vector<Seg> out;
    for (auto & g : heard) {
        const int64_t mid = (g.t0 + g.t1) / 2;
        bool inside = false;
        for (const auto & r : runs) inside = inside || (mid >= r.t0 && mid <= r.t1);
        if (!inside) out.push_back(std::move(g));
    }
    for (const auto & r : runs) {
        const char * lang = whisper_lang_str(r.lang);
        const int64_t t0 = r.t0 - 200, t1 = r.t1 + 200; // ms, a little around it
        const int b0 = (int) clamp64((t0 - offset) * kRate / 1000, 0, (int64_t) buf.size());
        const int b1 = (int) clamp64((t1 - offset) * kRate / 1000, b0, (int64_t) buf.size());
        if (b1 - b0 < kRate / 2) continue;
        std::fprintf(stderr, "ssv2-engine: %s from %.1f s to %.1f s, written down in it\n", lang, t0 / 1000.0, t1 / 1000.0);
        whisper_full_params po = p;
        po.language = lang;
        // The bar stays where it is (the piece was counted already); only a sign of life.
        po.progress_callback = [](whisper_context *, whisper_state *, int, void *) { alive(); };
        std::vector<float> part(kLeadIn, 0.0f);
        part.insert(part.end(), buf.begin() + b0, buf.begin() + b1);
        if (whisper_full(ctx, po, part.data(), (int) part.size()) != 0) fail("the transcription failed", 6);
        for (auto & g : segments(ctx, offset + (int64_t) (b0 - kLeadIn) * 1000 / kRate, dtw, lang)) out.push_back(std::move(g));
    }
    std::sort(out.begin(), out.end(), [](const Seg & x, const Seg & y) { return x.t0 < y.t0; });
    return out;
}

int transcribe(const Args & a) {
    whisper_context * ctx = load(a);
    std::vector<float> pcm = read_audio(a.audio);
    std::string language = a.language;

    Progress pr;
    whisper_full_params p = whisper_full_default_params(WHISPER_SAMPLING_BEAM_SEARCH);
    p.n_threads = a.threads;
    p.translate = a.translate;
    p.detect_language = false;
    p.no_context = true;        // never carry text into the next window: breaks repetition loops
    p.token_timestamps = true;
    p.print_progress = false;
    p.print_realtime = false;
    p.print_timestamps = false;
    p.print_special = false;
    p.suppress_nst = true;      // no "(music)" or "[applause]" made up in the silence
    p.beam_search.beam_size = a.beam;
    p.greedy.best_of = a.beam;
    if (!a.prompt.empty()) p.initial_prompt = a.prompt.c_str();
    p.progress_callback = on_progress;
    p.progress_callback_user_data = &pr;
    g_progress = &pr;

    std::vector<std::pair<int, int>> sp, win;
    if (a.vad_model.empty()) {
        // Everything in one pass (music, concerts): the model would carry
        // its own text from one 30 s piece into the next and, in songs,
        // fall into a loop that repeats the chorus over every verse. The
        // start prompt goes with it (whisper.cpp keeps both in one budget).
        p.n_max_text_ctx = 0;
        win.push_back({0, (int) pcm.size()});
    } else {
        sp = speech(a, pcm);
        win = windows(sp, pcm);
    }
    double total = 0;
    for (const auto & w : win) total += w.second - w.first;

    std::vector<Seg> segs;
    const char * found = nullptr;
    for (const auto & w : win) {
        const int s = w.first, e = w.second;
        if (e - s < kRate / 10) continue; // under 0.1 s: nothing to hear
        p.language = language.c_str();
        pr.part = (e - s) / total;
        // A short silence before the window ("Anlauf", as SuperSubtitler 1):
        // the model easily drops a word that starts at its very first sample.
        std::vector<float> buf(kLeadIn, 0.0f);
        buf.insert(buf.end(), pcm.begin() + s, pcm.begin() + e);
        if (whisper_full(ctx, p, buf.data(), (int) buf.size()) != 0) fail("the transcription failed", 6);
        if (!found) found = whisper_lang_str(whisper_full_lang_id(ctx));
        if (language == "auto" && found) language = found; // one language for the whole track
        const int64_t offset = ((int64_t) s - kLeadIn) * 1000 / kRate;
        auto heard = segments(ctx, offset, !a.dtw.empty(), nullptr);
        const int main_id = whisper_lang_id(language.c_str());
        const bool check = a.other_languages && !a.translate && main_id >= 0;
        if (check && !a.vad_model.empty() && maybe_other(ctx, main_id, a.threads)) {
            // Another language in this piece, maybe only in a part of it
            // (the film's end, then a song): only those parts are heard again.
            const int64_t from = (int64_t) s * 1000 / kRate, to = (int64_t) e * 1000 / kRate;
            auto runs = foreign(ctx, buf, offset, heard, from, to, main_id, a.threads);
            heard = rehear(ctx, p, buf, offset, std::move(heard), runs, !a.dtw.empty());
        } else if (check && a.vad_model.empty()) {
            // Music: the whole track was one pass, so the model's own hint
            // says nothing about the pieces. Each 30 s is asked once (one
            // more look at the sound), and only a piece that may be in
            // another language is checked part by part.
            std::vector<Run> runs;
            std::vector<float> probs(whisper_lang_max_id() + 1);
            for (int c = kLeadIn; c < (int) buf.size(); c += 30 * kRate) {
                alive();
                const int n = std::min((int) buf.size() - c, 30 * kRate);
                if (n < 2 * kRate) break;
                if (whisper_pcm_to_mel(ctx, buf.data() + c, n, a.threads) != 0) continue;
                if (whisper_lang_auto_detect(ctx, 0, a.threads, probs.data()) < 0) continue;
                float other = 0;
                for (int l = 0; l <= whisper_lang_max_id(); l++) if (l != main_id) other = std::max(other, probs[l]);
                if (other < kMaybeOther) continue;
                const int64_t from = offset + (int64_t) c * 1000 / kRate, to = from + (int64_t) n * 1000 / kRate;
                for (const auto & r : foreign(ctx, buf, offset, heard, from, to, main_id, a.threads)) {
                    if (!runs.empty() && runs.back().lang == r.lang && r.t0 - runs.back().t1 <= 2000) runs.back().t1 = r.t1;
                    else runs.push_back(r);
                }
            }
            if (!runs.empty()) heard = rehear(ctx, p, buf, offset, std::move(heard), runs, !a.dtw.empty());
        }
        for (auto & g : heard) segs.push_back(std::move(g));
        pr.done += pr.part;
    }

    std::string out = "{\"language\":";
    json_str(out, found ? found : (language == "auto" ? "" : language.c_str()));
    out += ",\"segments\":[";
    for (size_t i = 0; i < segs.size(); i++) out += (i ? "," : "") + segs[i].json;
    out += "],\"speech\":[";
    for (size_t i = 0; i < sp.size(); i++) {
        if (i) out += ',';
        out += "[" + std::to_string((int64_t) sp[i].first * 1000 / kRate) + "," + std::to_string((int64_t) sp[i].second * 1000 / kRate) + "]";
    }
    out += "]}\n";
    std::fputs(out.c_str(), stdout);
    whisper_free(ctx);
    return 0;
}

} // namespace

int main(int argc, char ** argv) {
    Args a = parse(argc, argv);
    if (a.cmd == "version") {
        ggml_backend_load_all();
        std::printf("{\"whisper\":\"%s\",\"devices\":[", whisper_version());
        for (size_t i = 0; i < ggml_backend_dev_count(); i++) {
            ggml_backend_dev_t d = ggml_backend_dev_get(i);
            std::string s;
            json_str(s, ggml_backend_dev_description(d));
            std::printf("%s{\"name\":\"%s\",\"description\":%s,\"gpu\":%s}", i ? "," : "", ggml_backend_dev_name(d), s.c_str(),
                        ggml_backend_dev_type(d) == GGML_BACKEND_DEVICE_TYPE_GPU ? "true" : "false");
        }
        std::printf("]}\n");
        return 0;
    }
    if (a.model.empty() || a.audio.empty()) fail("--model and --audio are needed");
    if (a.cmd == "detect") return detect(a);
    if (a.cmd == "transcribe") return transcribe(a);
    fail("unknown command " + a.cmd);
}
