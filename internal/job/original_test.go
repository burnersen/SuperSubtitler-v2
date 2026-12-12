// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package job

import (
	"strings"
	"testing"

	"github.com/burnersen/SuperSubtitler-v2/internal/engine"
	"github.com/burnersen/SuperSubtitler-v2/internal/subtitle"
)

func TestTheOriginalTrackHasEveryPartAsHeard(t *testing.T) {
	seg := func(t0, t1 int64, lang string, words ...string) engine.Segment {
		s := engine.Segment{T0: t0, T1: t1, Lang: lang}
		step := (t1 - t0) / int64(len(words))
		for i, w := range words {
			a := t0 + int64(i)*step
			s.Tokens = append(s.Tokens, engine.Token{T0: a, T1: a + step, TD: a + 150, P: 0.9, Bytes: []byte(" " + w)})
		}
		return s
	}
	out := &engine.Result{Segments: []engine.Segment{
		seg(1000, 3000, "", "Guten", "Abend."),
		seg(10000, 14000, "en", "Oh", "Danny", "boy."),
		seg(20000, 22000, "", "Danke", "schön."),
	}}
	s := Settings{Layout: subtitle.DefaultLayout()}
	heard := map[string][]subtitle.Cue{"en": subtitle.Build(&engine.Result{Segments: out.Segments[1:2]}, s.Layout)}
	var text []string
	for _, c := range originalCues(s, out, "de", heard) {
		text = append(text, strings.Join(c.Lines, " "))
	}
	if got := strings.Join(text, " | "); got != "Guten Abend. | Oh Danny boy. | Danke schön." {
		t.Fatalf("original: %s", got)
	}
	if got := originalLangs("de", heard); got != "German, English" {
		t.Fatalf("title: %s", got)
	}
}
