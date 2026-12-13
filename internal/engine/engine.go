// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

// Package engine runs ssv2-engine (engine/ssv2-engine.cpp, on whisper.cpp):
// which language a track speaks (Detect) and what is said when
// (Transcribe).
package engine

import (
	"bufio"
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/burnersen/SuperSubtitler-v2/internal/lang"
	"github.com/burnersen/SuperSubtitler-v2/internal/proc"
	"github.com/burnersen/SuperSubtitler-v2/internal/userr"
)

// Engine is the program and how it should run.
type Engine struct {
	Path    string
	Threads int  // 0: every core
	NoGPU   bool // only the processor
	Log     io.Writer
}

// Window is the language guess for 30 seconds of a sample.
type Window struct {
	OffsetMS int                `json:"offset_ms"`
	Probs    map[string]float64 `json:"probs"`
}

// Guess is the language of a track: the code and how sure (0..1).
type Guess struct {
	Lang string
	Sure float64
}

// Detect guesses the language of the audio file (raw 16 kHz float32) from
// windows of 30 seconds at the given offsets: each window votes with its
// probabilities, windows without speech count little.
func (e *Engine) Detect(ctx context.Context, model, audio string, offsetsMS []int) (Guess, error) {
	args := []string{"detect", "--model", model, "--audio", audio}
	if len(offsetsMS) > 0 {
		var s []string
		for _, o := range offsetsMS {
			s = append(s, strconv.Itoa(o))
		}
		args = append(args, "--offsets", strings.Join(s, ","))
	}
	out, err := e.run(ctx, nil, args...)
	if err != nil {
		return Guess{}, err
	}
	var res struct {
		Windows []Window `json:"windows"`
	}
	if err := json.Unmarshal(out, &res); err != nil {
		return Guess{}, fmt.Errorf("the engine's answer is not readable: %w", err)
	}
	return vote(res.Windows), nil
}

// vote adds up the windows' probabilities; a window counts by how sure it
// is of its best guess, so music and silence (flat probabilities) count
// little.
func vote(ws []Window) Guess {
	sum := map[string]float64{}
	total := 0.0
	for _, w := range ws {
		top := 0.0
		for _, p := range w.Probs {
			top = max(top, p)
		}
		for l, p := range w.Probs {
			sum[l] += p * top
		}
		total += top
	}
	var keys []string
	for k := range sum {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		return sum[keys[i]] > sum[keys[j]] || sum[keys[i]] == sum[keys[j]] && keys[i] < keys[j]
	})
	if len(keys) == 0 || total == 0 {
		return Guess{}
	}
	return Guess{Lang: lang.Code(keys[0]), Sure: sum[keys[0]] / total}
}

// Token is one piece of text with its time in milliseconds of the film.
// Bytes may end inside a UTF-8 character: join tokens before reading them
// as text.
type Token struct {
	T0, T1 int64
	TD     int64 // the moment the model aligns it to (DTW), -1 without
	P      float64
	Bytes  []byte
}

// Segment is one piece of the engine's result.
type Segment struct {
	T0, T1   int64
	NoSpeech float64 `json:"no_speech"`
	Lang     string  // set when the piece is in another language than the track (a song in English in a German film)
	Text     string
	Tokens   []Token
}

// Result is a transcription.
type Result struct {
	Language string
	Segments []Segment
	Speech   [][2]int64 // the silence filter's speech parts, ms
}

// Options of one transcription.
type Options struct {
	Model        string
	Language     string // engine code, "" or "auto" to detect
	Translate    bool   // into English
	VADModel     string // "" without the silence filter
	VADThreshold float64
	VADPadMS     int
	Beam         int
	Prompt       string
	Other        bool   // pieces clearly in another language are written down in that language (Segment.Lang)
	DTW          string // alignment heads of the model for exact word times ("turbo", "large-v3", "small"), "" without
}

// Transcribe runs the engine on audio (raw 16 kHz float32). progress gets
// 0..100.
func (e *Engine) Transcribe(ctx context.Context, audio string, o Options, progress func(int)) (*Result, error) {
	args := []string{"transcribe", "--model", o.Model, "--audio", audio}
	language := o.Language
	if language == "" {
		language = "auto"
	}
	args = append(args, "--language", language)
	if o.Translate {
		args = append(args, "--translate")
	}
	if o.VADModel != "" {
		args = append(args, "--vad-model", o.VADModel,
			"--vad-threshold", strconv.FormatFloat(o.VADThreshold, 'f', 2, 64),
			"--vad-pad", strconv.Itoa(o.VADPadMS))
	}
	if o.Beam > 0 {
		args = append(args, "--beam", strconv.Itoa(o.Beam))
	}
	if o.Prompt != "" {
		args = append(args, "--prompt", o.Prompt)
	}
	if o.DTW != "" {
		args = append(args, "--dtw", o.DTW)
	}
	if o.Other {
		args = append(args, "--other-languages")
	}
	out, err := e.run(ctx, progress, args...)
	if err != nil {
		return nil, err
	}
	return parseResult(out)
}

func parseResult(data []byte) (*Result, error) {
	var raw struct {
		Language string `json:"language"`
		Segments []struct {
			T0       int64   `json:"t0"`
			T1       int64   `json:"t1"`
			NoSpeech float64 `json:"no_speech"`
			Lang     string  `json:"lang"`
			Text     string  `json:"text"`
			Tokens   []struct {
				T0  int64   `json:"t0"`
				T1  int64   `json:"t1"`
				TD  *int64  `json:"td"`
				P   float64 `json:"p"`
				Hex string  `json:"hex"`
			} `json:"tokens"`
		} `json:"segments"`
		Speech [][2]int64 `json:"speech"`
	}
	// The engine passes the model's bytes through; a token may end inside
	// a UTF-8 character, which Go's decoder turns into U+FFFD. The Go side
	// joins tokens on bytes first (joinTokens), so nothing is lost here.
	if err := json.Unmarshal(bytes.ToValidUTF8(data, []byte("�")), &raw); err != nil {
		return nil, fmt.Errorf("the engine's answer is not readable: %w", err)
	}
	r := &Result{Language: lang.Code(raw.Language), Speech: raw.Speech}
	for _, s := range raw.Segments {
		seg := Segment{T0: s.T0, T1: s.T1, NoSpeech: s.NoSpeech, Lang: lang.Code(s.Lang), Text: s.Text}
		for _, t := range s.Tokens {
			b, err := hex.DecodeString(t.Hex)
			if err != nil {
				return nil, fmt.Errorf("the engine's answer is not readable: %w", err)
			}
			td := int64(-1)
			if t.TD != nil {
				td = *t.TD
			}
			seg.Tokens = append(seg.Tokens, Token{T0: t.T0, T1: t.T1, TD: td, P: t.P, Bytes: b})
		}
		r.Segments = append(r.Segments, seg)
	}
	return r, nil
}

// Devices asks the engine what it can compute on ("CPU", "Vulkan0" ...).
func (e *Engine) Devices(ctx context.Context) (gpu []string, err error) {
	out, err := e.run(ctx, nil, "version")
	if err != nil {
		return nil, err
	}
	var v struct {
		Devices []struct {
			Description string `json:"description"`
			GPU         bool   `json:"gpu"`
		} `json:"devices"`
	}
	if err := json.Unmarshal(out, &v); err != nil {
		return nil, err
	}
	for _, d := range v.Devices {
		if d.GPU {
			gpu = append(gpu, d.Description)
		}
	}
	return gpu, nil
}

func (e *Engine) run(ctx context.Context, progress func(int), args ...string) ([]byte, error) {
	if e.Threads > 0 {
		args = append(args, "--threads", strconv.Itoa(e.Threads))
	}
	if e.NoGPU {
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
			if e.Log != nil {
				fmt.Fprintln(e.Log, line)
			}
		}
		_, _ = io.Copy(io.Discard, pr) // ignore: drain
	}()
	// The engine says nothing while it encodes a window; on a slow
	// processor with the largest model that can take minutes.
	err := proc.Run(ctx, proc.Options{Stdout: &stdout, Stderr: pw, Silence: 20 * time.Minute, Idle: true}, e.Path, args...)
	pw.Close() // ignore: ends the reader
	<-done
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		msg := tail.String()
		if errors.Is(err, proc.ErrSilent) {
			return nil, userr.New(fmt.Errorf("%w; its last messages: %s", err, msg), "The speech engine got stuck (no progress for 20 minutes)", "Start it again with Again. If it keeps happening, please send the log file.")
		}
		return nil, userr.New(fmt.Errorf("%w: %s", err, msg), "The speech engine failed", "The log file has its last messages. Try again; with setting gpu=off it runs on the processor only.")
	}
	return stdout.Bytes(), nil
}

// lastLines keeps the last n lines of the engine's messages for an error.
type lastLines struct {
	n     int
	lines []string
}

func (l *lastLines) add(s string) {
	l.lines = append(l.lines, s)
	if len(l.lines) > l.n {
		l.lines = l.lines[1:]
	}
}

func (l *lastLines) String() string { return strings.Join(l.lines, " | ") }

// DTWPreset names the alignment heads of a model by its file name, for
// exact word times; "" for a model it does not know (then the times of the
// timestamp tokens are used, which are rougher).
func DTWPreset(modelPath string) string {
	name := strings.ToLower(filepath.Base(modelPath))
	for _, p := range []struct{ part, preset string }{
		{"large-v3-turbo", "turbo"}, {"large-v3", "large-v3"},
		{"small.en", "small.en"}, {"small", "small"}, {"medium", "medium"}, {"base", "base"}, {"tiny", "tiny"},
	} {
		if strings.Contains(name, p.part) {
			return p.preset
		}
	}
	return ""
}
