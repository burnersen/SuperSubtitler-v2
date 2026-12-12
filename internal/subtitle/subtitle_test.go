// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package subtitle

import (
	"testing"

	"github.com/burnersen/SuperSubtitler-v2/internal/engine"
)

func tok(t0, t1, td int64, text string) engine.Token {
	return engine.Token{T0: t0, T1: t1, TD: td, P: 0.9, Bytes: []byte(text)}
}

func TestWordsStartAtTheAlignedMoment(t *testing.T) {
	r := &engine.Result{Segments: []engine.Segment{{T0: 0, T1: 3000, Tokens: []engine.Token{
		tok(1000, 1200, 1400, " Hello"), tok(1200, 1300, 1450, ","), tok(1300, 1600, 1900, " world"), tok(1600, 1700, -1, "."),
	}}}}
	w := Words(r)
	if len(w) != 2 || w[0].text != "Hello," || w[1].text != "world." {
		t.Fatalf("%+v", w)
	}
	if w[0].start != 1.25 || w[1].start != 1.75 || w[1].end != 1.83 { // end: at least minWordMs after the moved start
		t.Fatalf("times %+v", w)
	}
	// Without alignment the token times are used.
	r.Segments[0].Tokens[0].TD = -1
	if w := Words(r); w[0].start != 1.0 {
		t.Fatalf("without DTW %+v", w[0])
	}
}

func TestWordsLeaveTheSilence(t *testing.T) {
	words := []wordTS{
		{start: 13.06, end: 14.40, text: "Well,"}, // stretched over the silence 13.06 to 14.39
		{start: 14.40, end: 14.80, text: "hello"},
		{start: 20.0, end: 21.5, text: "bye"}, // ends in the silence after 21.0
	}
	snapToSpeech(words, [][2]int64{{1980, 13060}, {14390, 21000}})
	if words[0].start != 14.39 || words[0].end != 14.40 {
		t.Fatalf("start in a silence: %+v", words[0])
	}
	if words[1].start != 14.40 {
		t.Fatalf("a word in speech moved: %+v", words[1])
	}
	if words[2].end != 21.0 {
		t.Fatalf("end in a silence: %+v", words[2])
	}
}
