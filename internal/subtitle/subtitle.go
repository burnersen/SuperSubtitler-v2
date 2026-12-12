// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

// Package subtitle turns the engine's result into finished subtitles: words
// with their times, grouped into readable cues (layout.go), cleaned of
// junk (cleaner.go), written as SRT.
package subtitle

import (
	"strings"
	"unicode/utf8"

	"github.com/burnersen/SuperSubtitler-v2/internal/engine"
)

// Layout are the rules a subtitle follows (close to Netflix and BBC).
type Layout struct {
	MaxCharsPerLine int
	MaxLines        int
	MaxCPS          float64 // characters per second, soft
	MinDurMs        int
	MaxDurMs        int
	MinGapMs        int // between two subtitles, against flicker
	GapSplitMs      int // a pause this long starts a new subtitle
}

// DefaultLayout is SuperSubtitler's tested default.
func DefaultLayout() Layout {
	return Layout{MaxCharsPerLine: 42, MaxLines: 2, MaxCPS: 17, MinDurMs: 833, MaxDurMs: 7000, MinGapMs: 83, GapSplitMs: 500}
}

// Cue is one finished subtitle; times in seconds.
type Cue struct {
	Start, End float64
	Lines      []string
	Speaker    int // noSpeaker without speaker marking
}

const noSpeaker = -1

// wordTS is one word with its times in seconds.
type wordTS struct {
	start   float64
	end     float64
	text    string
	speaker int  // noSpeaker without speaker marking
	space   bool // the engine put a space before it (see joinWord)
}

// Build turns a transcription into cues. Segments the model itself thinks
// are no speech, and that it is unsure of, are left out: that is where
// made-up text in music or silence comes from.
func Build(r *engine.Result, s Layout) []Cue {
	words := Words(r)
	if len(words) == 0 {
		return nil
	}
	cues := groupCues(words, s)
	cues = mergeDialogue(cues, s)
	clampToSpeech(cues, r.Speech, s)
	enforceTiming(cues, s)
	return cues
}

// Words joins the engine's tokens into words: a token that starts with a
// space starts a new word, every other one belongs to the word before
// (punctuation, the rest of a long word, the bytes of a Chinese character).
func Words(r *engine.Result) []wordTS {
	var out []wordTS
	for _, seg := range r.Segments {
		if junkSegment(seg) {
			continue
		}
		var cur []byte
		var t0, t1 int64
		flush := func() {
			text := cleanText(string(cur))
			if text != "" {
				out = append(out, wordTS{
					start: float64(t0) / 1000, end: float64(t1) / 1000, text: text,
					speaker: noSpeaker, space: len(cur) > 0 && cur[0] == ' ',
				})
			}
			cur = nil
		}
		for _, t := range seg.Tokens {
			if len(t.Bytes) == 0 || isSpecial(t.Bytes) {
				continue
			}
			newWord := t.Bytes[0] == ' ' && utf8.Valid(cur)
			if newWord && len(cur) > 0 {
				flush()
			}
			if len(cur) == 0 {
				t0 = t.T0
			}
			cur = append(cur, t.Bytes...)
			t1 = max(t.T1, t0)
		}
		flush()
	}
	return out
}

// isSpecial: the engine's own marks like "[_BEG_]" or "[_TT_150]".
func isSpecial(b []byte) bool {
	s := string(b)
	return strings.HasPrefix(s, "[_") && strings.HasSuffix(s, "]")
}

// junkSegment: the model says it is probably no speech, and it is unsure
// of what it wrote.
func junkSegment(seg engine.Segment) bool {
	if seg.NoSpeech < 0.6 || len(seg.Tokens) == 0 {
		return false
	}
	sum := 0.0
	for _, t := range seg.Tokens {
		sum += t.P
	}
	return sum/float64(len(seg.Tokens)) < 0.5
}

// clampToSpeech: a subtitle never stays on beyond the end of the speech it
// belongs to (with a little time for reading), the whole point of the
// silence filter. speech are the filter's parts in ms.
func clampToSpeech(cues []Cue, speech [][2]int64, s Layout) {
	if len(speech) == 0 {
		return
	}
	hold := float64(s.MinDurMs) / 1000
	for i := range cues {
		mid := (cues[i].Start + cues[i].End) / 2
		for _, sp := range speech {
			st, en := float64(sp[0])/1000, float64(sp[1])/1000
			if mid >= st && mid <= en+hold {
				if cues[i].End > en+hold {
					cues[i].End = max(en+hold, cues[i].Start+hold)
				}
				break
			}
		}
	}
}
