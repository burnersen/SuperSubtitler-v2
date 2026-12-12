// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only
//
// ssv2-translate: the small program between SuperSubtitler-v2 and
// llama.cpp that translates subtitle text with MADLAD-400 (Google, Apache
// 2.0; the same model as SuperSubtitler 1). It is built together with
// llama.cpp by .github/workflows/translator.yml.
//
//   ssv2-translate --model M --to LANG [--threads N] [--no-gpu]
//   ssv2-translate version
//
// Reads one text per line from stdin (UTF-8; a line break inside a text is
// written as the two characters \n) and writes its translation as one line
// to stdout, in the same order, each as soon as it is done. Progress goes
// to stderr as lines "progress N" (texts done); llama.cpp's own messages
// also go to stderr.

#include "llama.h"
#include "ggml-backend.h"

#include <cstdio>
#include <cstdlib>
#include <iostream>
#include <string>
#include <thread>
#include <vector>

namespace {

[[noreturn]] void fail(const std::string & msg, int code = 2) {
    std::fprintf(stderr, "ssv2-translate: %s\n", msg.c_str());
    std::exit(code);
}

void set_tokens(llama_batch_ext * batch, const llama_token * tokens, int n, llama_pos pos0) {
    llama_batch_ext_clear(batch);
    for (int i = 0; i < n; i++) {
        const int32_t idx = llama_batch_ext_add_token(batch, 0, tokens[i]);
        const llama_pos pos = pos0 + i;
        llama_batch_ext_set_pos(batch, idx, &pos);
    }
    llama_batch_ext_set_output_logits(batch, n - 1, true);
}

std::string piece(const llama_vocab * vocab, llama_token t) {
    char buf[256];
    int n = llama_token_to_piece(vocab, t, buf, sizeof buf, 0, false);
    return n > 0 ? std::string(buf, n) : std::string();
}

} // namespace

int main(int argc, char ** argv) {
    std::string model_path, to;
    int threads = 0;
    bool no_gpu = false;
    if (argc >= 2 && std::string(argv[1]) == "version") {
        ggml_backend_load_all();
        std::printf("{\"llama\":\"ok\",\"devices\":%zu}\n", ggml_backend_dev_count());
        return 0;
    }
    for (int i = 1; i < argc; i++) {
        std::string k = argv[i];
        auto next = [&]() -> std::string {
            if (i + 1 >= argc) fail("missing value for " + k);
            return argv[++i];
        };
        if (k == "--model") model_path = next();
        else if (k == "--to") to = next();
        else if (k == "--threads") threads = std::stoi(next());
        else if (k == "--no-gpu") no_gpu = true;
        else fail("unknown argument " + k);
    }
    if (model_path.empty() || to.empty()) fail("--model and --to are needed");
    if (threads <= 0) {
        threads = (int) std::thread::hardware_concurrency();
        if (threads <= 0) threads = 4;
    }

    llama_log_set([](ggml_log_level level, const char * text, void *) {
        if (level >= GGML_LOG_LEVEL_WARN) std::fputs(text, stderr);
    }, nullptr);
    ggml_backend_load_all();
    llama_model_params mp = llama_model_default_params();
    mp.n_gpu_layers = no_gpu ? 0 : 999;
    llama_model * model = llama_model_load_from_file(model_path.c_str(), mp);
    if (!model) fail("cannot load the model " + model_path, 4);
    if (!llama_model_has_encoder(model)) fail("not a translation model (no encoder): " + model_path, 4);
    const llama_vocab * vocab = llama_model_get_vocab(model);

    llama_context_params cp = llama_context_default_params();
    cp.n_ctx = 1024;
    cp.n_batch = 512;
    cp.n_threads = threads;
    cp.n_threads_batch = threads;
    llama_context * ctx = llama_init_from_model(model, cp);
    if (!ctx) fail("cannot make the context", 4);
    llama_sampler * smpl = llama_sampler_chain_init(llama_sampler_chain_default_params());
    llama_sampler_chain_add(smpl, llama_sampler_init_greedy());
    llama_batch_ext * batch = llama_batch_ext_init(ctx);

    llama_token start = llama_model_decoder_start_token(model);
    if (start == LLAMA_TOKEN_NULL) start = llama_vocab_bos(vocab);
    const std::string prefix = "<2" + to + "> ";

    std::string line;
    int done = 0;
    while (std::getline(std::cin, line)) {
        if (!line.empty() && line.back() == '\r') line.pop_back();
        std::string out;
        if (line.find_first_not_of(" \t") != std::string::npos) {
            std::string text = prefix + line;
            int n = -llama_tokenize(vocab, text.c_str(), (int32_t) text.size(), nullptr, 0, true, true);
            std::vector<llama_token> toks(n);
            if (llama_tokenize(vocab, text.c_str(), (int32_t) text.size(), toks.data(), n, true, true) < 0) fail("cannot tokenize", 5);
            if (n > 500) toks.resize(500), n = 500; // the model reads up to 512
            llama_memory_clear(llama_get_memory(ctx), true);
            set_tokens(batch, toks.data(), n, 0);
            if (llama_process(ctx, LLAMA_PROCESS_TYPE_ENCODE, batch)) fail("the encoder failed", 6);
            set_tokens(batch, &start, 1, 0);
            const int max_new = 2 * n + 32;
            for (int pos = 1; pos <= max_new; pos++) {
                if (llama_process(ctx, LLAMA_PROCESS_TYPE_DECODE, batch)) fail("the decoder failed", 6);
                llama_token t = llama_sampler_sample(smpl, ctx, -1);
                if (llama_vocab_is_eog(vocab, t)) break;
                out += piece(vocab, t);
                set_tokens(batch, &t, 1, pos);
            }
            llama_sampler_reset(smpl);
            size_t b = out.find_first_not_of(' ');
            out = b == std::string::npos ? std::string() : out.substr(b);
        }
        std::fputs(out.c_str(), stdout);
        std::fputc('\n', stdout);
        std::fflush(stdout);
        std::fprintf(stderr, "progress %d\n", ++done);
        std::fflush(stderr);
    }
    llama_batch_ext_free(batch);
    llama_sampler_free(smpl);
    llama_free(ctx);
    llama_model_free(model);
    return 0;
}
