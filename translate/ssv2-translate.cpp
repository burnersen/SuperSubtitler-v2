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

    // Several sentences at once: the encoder reads them in one batch
    // (cross attention keeps them apart by sequence) and the decoder makes
    // the next word of all of them in one step, so the weights are read once
    // for all. On a processor this is several times faster than one by one.
    const int kSeqs = 16;
    const int kBatch = 1024; // encoder tokens of one group at most
    llama_context_params cp = llama_context_default_params();
    cp.n_ctx = 1024 * kSeqs;
    cp.n_batch = kBatch;
    cp.n_ubatch = kBatch;
    cp.n_seq_max = kSeqs;
    // One cache for all (T5's position bias does not fit one per sequence),
    // read with a plain mask: no flash attention, which T5's bias rules out.
    cp.kv_unified = true;
    cp.flash_attn_type = LLAMA_FLASH_ATTN_TYPE_DISABLED;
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

    auto tokenize = [&](const std::string & line) {
        std::string text = prefix + line;
        int n = -llama_tokenize(vocab, text.c_str(), (int32_t) text.size(), nullptr, 0, true, true);
        std::vector<llama_token> toks(n);
        if (llama_tokenize(vocab, text.c_str(), (int32_t) text.size(), toks.data(), n, true, true) < 0) fail("cannot tokenize", 5);
        if (n > 500) toks.resize(500); // the model reads up to 512
        return toks;
    };
    auto add = [&](llama_seq_id seq, llama_token t, llama_pos pos, bool logits) {
        const int32_t idx = llama_batch_ext_add_token(batch, seq, t);
        llama_batch_ext_set_pos(batch, idx, &pos);
        if (logits) llama_batch_ext_set_output_logits(batch, idx, true);
        return idx;
    };

    struct Item { std::string out; std::vector<llama_token> toks; bool empty; };
    std::string line;
    int done = 0;
    bool eof = false;
    while (!eof) {
        // Read a group: up to kSeqs texts with up to kBatch tokens together.
        std::vector<Item> group;
        int total = 0;
        while ((int) group.size() < kSeqs) {
            if (!std::getline(std::cin, line)) { eof = true; break; }
            if (!line.empty() && line.back() == '\r') line.pop_back();
            Item it;
            it.empty = line.find_first_not_of(" \t") == std::string::npos;
            if (!it.empty) it.toks = tokenize(line);
            group.push_back(it);
            total += (int) it.toks.size();
            if (total >= kBatch - 500) break; // the next one may be long
        }
        if (group.empty()) break;
        std::vector<int> seqs; // index in group of each sequence
        for (int i = 0; i < (int) group.size(); i++) if (!group[i].empty) seqs.push_back(i);
        if (!seqs.empty()) {
            llama_memory_clear(llama_get_memory(ctx), true);
            llama_batch_ext_clear(batch);
            for (int s = 0; s < (int) seqs.size(); s++) {
                const auto & toks = group[seqs[s]].toks;
                for (int k = 0; k < (int) toks.size(); k++) add(s, toks[k], k, k + 1 == (int) toks.size());
            }
            if (llama_process(ctx, LLAMA_PROCESS_TYPE_ENCODE, batch)) fail("the encoder failed", 6);
            std::vector<llama_token> next(seqs.size(), start);
            std::vector<bool> live(seqs.size(), true);
            std::vector<int> max_new(seqs.size());
            for (int s = 0; s < (int) seqs.size(); s++) max_new[s] = 2 * (int) group[seqs[s]].toks.size() + 32;
            for (int pos = 0;; pos++) {
                llama_batch_ext_clear(batch);
                std::vector<int> idx(seqs.size(), -1);
                int n = 0;
                for (int s = 0; s < (int) seqs.size(); s++) {
                    if (live[s]) idx[s] = add(s, next[s], pos, true), n++;
                }
                if (n == 0) break;
                if (llama_process(ctx, LLAMA_PROCESS_TYPE_DECODE, batch)) fail("the decoder failed", 6);
                for (int s = 0; s < (int) seqs.size(); s++) {
                    if (!live[s]) continue;
                    llama_token t = llama_sampler_sample(smpl, ctx, idx[s]);
                    llama_sampler_reset(smpl);
                    if (llama_vocab_is_eog(vocab, t) || pos + 1 >= max_new[s]) { live[s] = false; continue; }
                    group[seqs[s]].out += piece(vocab, t);
                    next[s] = t;
                }
            }
        }
        for (auto & it : group) {
            size_t b = it.out.find_first_not_of(' ');
            std::string out = b == std::string::npos ? std::string() : it.out.substr(b);
            std::fputs(out.c_str(), stdout);
            std::fputc('\n', stdout);
            std::fprintf(stderr, "progress %d\n", ++done);
        }
        std::fflush(stdout);
        std::fflush(stderr);
    }
    llama_batch_ext_free(batch);
    llama_sampler_free(smpl);
    llama_free(ctx);
    llama_model_free(model);
    return 0;
}
