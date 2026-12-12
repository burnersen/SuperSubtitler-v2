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
//
// A is raw 16 kHz mono float32 (FFmpeg: -f f32le). Token times are on the
// original timeline even with the silence filter (whisper.cpp maps them back),
// which whisper-cli's JSON does not do. Progress goes to stderr as lines
// "progress N"; whisper.cpp's own messages also go to stderr.

#include "whisper.h"
#include "ggml-backend.h"

#include <algorithm>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <map>
#include <string>
#include <thread>
#include <vector>

namespace {

struct Args {
    std::string cmd, model, audio, language = "auto", vad_model, prompt, offsets;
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

void on_progress(whisper_context *, whisper_state *, int progress, void *) {
    std::fprintf(stderr, "progress %d\n", progress);
    std::fflush(stderr);
}

int transcribe(const Args & a) {
    whisper_context * ctx = load(a);
    std::vector<float> pcm = read_audio(a.audio);

    whisper_full_params p = whisper_full_default_params(WHISPER_SAMPLING_BEAM_SEARCH);
    p.n_threads = a.threads;
    p.translate = a.translate;
    p.language = a.language.c_str();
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
    if (!a.vad_model.empty()) {
        p.vad = true;
        p.vad_model_path = a.vad_model.c_str();
        p.vad_params = whisper_vad_default_params();
        p.vad_params.threshold = a.vad_threshold;
        p.vad_params.speech_pad_ms = a.vad_pad;
    }
    if (whisper_full(ctx, p, pcm.data(), (int) pcm.size()) != 0) fail("the transcription failed", 6);

    std::string out = "{\"language\":";
    json_str(out, whisper_lang_str(whisper_full_lang_id(ctx)));
    out += ",\"segments\":[";
    const int n = whisper_full_n_segments(ctx);
    const whisper_token eot = whisper_token_eot(ctx);
    for (int i = 0; i < n; i++) {
        if (i) out += ',';
        out += "{\"t0\":" + std::to_string(whisper_full_get_segment_t0(ctx, i) * 10) +
               ",\"t1\":" + std::to_string(whisper_full_get_segment_t1(ctx, i) * 10) +
               ",\"no_speech\":" + std::to_string(whisper_full_get_segment_no_speech_prob(ctx, i)) + ",\"text\":";
        json_str(out, whisper_full_get_segment_text(ctx, i));
        out += ",\"tokens\":[";
        const int nt = whisper_full_n_tokens(ctx, i);
        bool first = true;
        for (int j = 0; j < nt; j++) {
            whisper_token id = whisper_full_get_token_id(ctx, i, j);
            if (id >= eot) continue; // special tokens: timestamps, start, end
            if (!first) out += ',';
            first = false;
            out += "{\"t0\":" + std::to_string(whisper_full_get_token_t0(ctx, i, j) * 10) +
                   ",\"t1\":" + std::to_string(whisper_full_get_token_t1(ctx, i, j) * 10) +
                   ",\"p\":" + std::to_string(whisper_full_get_token_p(ctx, i, j)) + ",\"hex\":\"";
            // As hex: a token may end in the middle of a UTF-8 character
            // (Chinese, Japanese), which no JSON string can carry.
            for (const unsigned char * c = (const unsigned char *) whisper_full_get_token_text(ctx, i, j); *c; c++) {
                char h[3];
                std::snprintf(h, sizeof h, "%02x", *c);
                out += h;
            }
            out += "\"}";
        }
        out += "]}";
    }
    out += "],\"speech\":[";
    const int nv = whisper_full_n_vad_segments(ctx);
    for (int i = 0; i < nv; i++) {
        if (i) out += ',';
        out += "[" + std::to_string(whisper_full_get_vad_segment_t0(ctx, i) * 10) + "," +
               std::to_string(whisper_full_get_vad_segment_t1(ctx, i) * 10) + "]";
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
