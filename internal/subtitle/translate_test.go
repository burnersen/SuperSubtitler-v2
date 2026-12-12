// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package subtitle

import (
	"strings"
	"testing"
)

func TestHalfSentencesAreTranslatedTogether(t *testing.T) {
	cues := []Cue{
		{Start: 1, End: 2, Lines: []string{"I have to say"}, Speaker: noSpeaker},
		{Start: 2.1, End: 3, Lines: []string{"it again."}, Speaker: noSpeaker},
		{Start: 4, End: 5, Lines: []string{"- Who?", "- Me."}, Speaker: noSpeaker},
		{Start: 6, End: 7, Lines: []string{"Fine."}, Speaker: noSpeaker},
	}
	units := Units(cues)
	var texts []string
	for _, u := range units {
		texts = append(texts, u.Text)
	}
	want := []string{"I have to say it again.", "Who?", "Me.", "Fine."}
	if strings.Join(texts, "|") != strings.Join(want, "|") {
		t.Fatalf("units %q, want %q", texts, want)
	}
	out := ApplyTranslations(cues, units, []string{"Ich muss es noch einmal sagen.", "Wer?", "Ich.", "Gut."}, DefaultLayout())
	if len(out) != 4 {
		t.Fatalf("%d cues, want 4: %+v", len(out), out)
	}
	if got := strings.Join(out[0].Lines, " ") + " " + strings.Join(out[1].Lines, " "); got != "Ich muss es noch einmal sagen." {
		t.Errorf("the sentence over two cues became %q", got)
	}
	if out[0].Start != 1 || out[1].Start != 2.1 {
		t.Errorf("times changed: %v %v", out[0].Start, out[1].Start)
	}
	if strings.Join(out[2].Lines, "|") != "- Wer?|- Ich." {
		t.Errorf("dialogue %q", out[2].Lines)
	}
}
