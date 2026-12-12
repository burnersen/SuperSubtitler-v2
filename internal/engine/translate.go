// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package engine

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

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
	var in strings.Builder
	for _, s := range texts {
		// One text per line: a line break inside a text becomes a space.
		in.WriteString(strings.Join(strings.Fields(s), " "))
		in.WriteByte('\n')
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
			return nil, userr.New(err, "The translator hung (no sign of life for 10 minutes)", "Try again; with setting gpu=off it runs on the processor only.")
		}
		return nil, userr.New(fmt.Errorf("%w: %s", err, tail.String()), "The translator failed", "The log file has its last messages. Try again; with setting gpu=off it runs on the processor only.")
	}
	return parseLines(stdout.String(), len(texts))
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
