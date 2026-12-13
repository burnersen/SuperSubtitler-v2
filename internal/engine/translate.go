// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package engine

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/burnersen/SuperSubtitler-v2/internal/proc"
	"github.com/burnersen/SuperSubtitler-v2/internal/userr"
)

// Translator runs ssv2-translate (translate/ssv2-translate.cpp, on
// llama.cpp with MADLAD-400).
type Translator struct {
	Path    string
	Model   string
	Threads int  // 0: every core
	NoGPU   bool // only the processor
	Log     io.Writer
}

// Translate translates texts into language to (a code like "de"), one
// result per text in the same order. progress gets the number of texts
// done.
func (t *Translator) Translate(ctx context.Context, to string, texts []string, progress func(done int)) ([]string, error) {
	if len(texts) == 0 {
		return nil, nil
	}
	// MADLAD-400 translates sentence by sentence: given two sentences at
	// once it often leaves out the second ("Well, hello, Jim. Well, hello,
	// Hildy." became "Hallo, Jim."). So every sentence is a line of its own.
	var parts []int   // sentences per text
	var sent []string // every sentence
	for _, s := range texts {
		ss := Sentences(s)
		parts = append(parts, len(ss))
		sent = append(sent, ss...)
	}
	// Like SuperSubtitler 1: every sentence once ("Hello, Hildy." comes
	// often), sorted by length, so the sentences translated together end
	// at about the same time.
	uniq := slices.Clone(sent)
	slices.SortFunc(uniq, func(a, b string) int { return cmp.Or(len(a)-len(b), strings.Compare(a, b)) })
	uniq = slices.Compact(uniq)
	var in strings.Builder
	for _, x := range uniq {
		in.WriteString(x)
		in.WriteByte('\n')
	}
	total := len(uniq)
	if total == 0 {
		return make([]string, len(texts)), nil
	}
	if progress != nil {
		// progress counts texts, the translator sentences.
		inner := progress
		progress = func(done int) { inner(done * len(texts) / total) }
	}
	args := []string{"--model", t.Model, "--to", to}
	if t.Threads > 0 {
		args = append(args, "--threads", strconv.Itoa(t.Threads))
	}
	if t.NoGPU {
		args = append(args, "--no-gpu")
	}
	var stdout bytes.Buffer
	pr, pw := io.Pipe()
	tail := &lastLines{n: 15}
	done := make(chan struct{})
	go func() {
		defer close(done)
		sc := bufio.NewScanner(pr)
		sc.Buffer(make([]byte, 64<<10), 1<<20)
		for sc.Scan() {
			line := sc.Text()
			if v, ok := strings.CutPrefix(line, "progress "); ok {
				if n, err := strconv.Atoi(v); err == nil && progress != nil {
					progress(n)
				}
				continue
			}
			tail.add(line)
			if t.Log != nil {
				fmt.Fprintln(t.Log, line)
			}
		}
		_, _ = io.Copy(io.Discard, pr) // ignore: drain
	}()
	err := proc.Run(ctx, proc.Options{Stdin: strings.NewReader(in.String()), Stdout: &stdout, Stderr: pw, Silence: 10 * time.Minute, Idle: true}, t.Path, args...)
	pw.Close() // ignore: ends the reader
	<-done
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if errors.Is(err, proc.ErrSilent) {
			return nil, userr.New(err, "The translator got stuck (no progress for 10 minutes)", "Start it again with Again. If it keeps happening, please send the log file.")
		}
		return nil, userr.New(fmt.Errorf("%w: %s", err, tail.String()), "The translator failed", "The log file has its last messages. Try again; with setting gpu=off it runs on the processor only.")
	}
	got, err := parseLines(stdout.String(), total)
	if err != nil {
		return nil, err
	}
	of := make(map[string]string, total)
	for i, x := range uniq {
		of[x] = got[i]
	}
	lines := make([]string, len(sent))
	for i, x := range sent {
		l := of[x]
		// For a short sentence the model likes to start a dialogue line.
		if !strings.HasPrefix(x, "-") {
			for _, d := range []string{"- ", "– ", "— "} {
				l = strings.TrimSpace(strings.TrimPrefix(l, d))
			}
		}
		lines[i] = l
	}
	out := make([]string, len(texts))
	k := 0
	for i, n := range parts {
		out[i] = strings.Join(slices.DeleteFunc(slices.Clone(lines[k:k+n]), func(s string) bool { return s == "" }), " ")
		k += n
	}
	return out, nil
}

// abbreviations end with a dot but rarely end a sentence.
var abbreviations = []string{"mr.", "mrs.", "ms.", "dr.", "st.", "jr.", "sr.", "prof.", "vs.", "etc.", "e.g.", "i.e.", "z.b.", "bzw.", "nr.", "hr.", "fr.", "u.a.", "ca."}

// Sentences splits a text into its sentences (one at least, for a text
// that is not empty), with the spaces made single.
func Sentences(text string) []string {
	words := strings.Fields(text)
	var out []string
	start := 0
	for i, w := range words {
		end := strings.TrimRight(w, `"')]»“”’`)
		if i == len(words)-1 || end == "" || !strings.ContainsAny(end[len(end)-1:], ".!?…。！？") {
			continue
		}
		if slices.Contains(abbreviations, strings.ToLower(end)) || isInitial(end) {
			continue
		}
		out = append(out, strings.Join(words[start:i+1], " "))
		start = i + 1
	}
	if start < len(words) {
		out = append(out, strings.Join(words[start:], " "))
	}
	return out
}

// isInitial: "J." of "J. Smith".
func isInitial(w string) bool {
	r := []rune(w)
	return len(r) == 2 && r[1] == '.' && unicode.IsUpper(r[0])
}

// parseLines splits the translator's output into n lines.
func parseLines(out string, n int) ([]string, error) {
	out = strings.ReplaceAll(out, "\r\n", "\n")
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if len(lines) != n {
		return nil, userr.New(fmt.Errorf("%d lines for %d texts", len(lines), n), "The translator gave an incomplete answer", "Try again. If it happens again, please report it.")
	}
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	return lines, nil
}
