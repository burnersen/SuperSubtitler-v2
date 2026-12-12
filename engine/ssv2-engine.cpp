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
//                          [--dtw turbo|large-v3|small]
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
    bool translate = false, no_gpu = false;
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

// segments appends the result of one window; offset in ms.
void segments(whisper_context * ctx, int64_t offset, bool dtw, bool & first_seg, std::string & out) {
    const int n = whisper_full_n_segments(ctx);
    const whisper_token eot = whisper_token_eot(ctx);
    for (int i = 0; i < n; i++) {
        if (!first_seg) out += ',';
        first_seg = false;
        out += "{\"t0\":" + std::to_string(offset + whisper_full_get_segment_t0(ctx, i) * 10) +
               ",\"t1\":" + std::to_string(offset + whisper_full_get_segment_t1(ctx, i) * 10) +
               ",\"no_speech\":" + std::to_string(whisper_full_get_segment_no_speech_prob(ctx, i)) + ",\"text\":";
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

    std::string segs;
    bool first_seg = true;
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
        segments(ctx, ((int64_t) s - kLeadIn) * 1000 / kRate, !a.dtw.empty(), first_seg, segs);
        pr.done += pr.part;
    }

    std::string out = "{\"language\":";
    json_str(out, found ? found : (language == "auto" ? "" : language.c_str()));
    out += ",\"segments\":[" + segs + "],\"speech\":[";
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
