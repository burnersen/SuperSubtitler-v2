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

func TestAnExistingSRTIsReadWithItsTimes(t *testing.T) {
	srt := "\ufeff1\r\n00:00:01,500 --> 00:00:03,250\r\n<i>Hello,</i>\r\n{\\an8}world.\r\n\r\n2\r\n00:01:02.05 --> 00:01:04,000 X1:10\r\n- Who?\r\n- Me.\r\n\r\n"
	cues := ParseSRT(srt)
	if len(cues) != 2 {
		t.Fatalf("%d cues: %+v", len(cues), cues)
	}
	if cues[0].Start != 1.5 || cues[0].End != 3.25 || strings.Join(cues[0].Lines, "|") != "Hello,|world." {
		t.Errorf("first cue %+v", cues[0])
	}
	if cues[1].Start != 62.05 || !isDialogue(cues[1]) {
		t.Errorf("second cue %+v", cues[1])
	}
	units := Units(cues)
	out := ApplyTranslationsKeepTimes(cues, units, []string{"Hallo, Welt.", "Wer?", "Ich."}, DefaultLayout())
	if len(out) != 2 || out[0].Start != 1.5 || out[0].End != 3.25 || out[1].End != 64 {
		t.Errorf("times changed: %+v", out)
	}
}

func TestTimesAreWrittenAsRead(t *testing.T) {
	for _, s := range []string{"00:00:01,352", "00:01:31,250", "01:02:03,999"} {
		cues := ParseSRT("1\n" + s + " --> 02:00:00,000\nHello.\n")
		if len(cues) != 1 || srtTime(cues[0].Start) != s {
			t.Errorf("%s came back as %v", s, cues)
		}
	}
}

func TestASongIsMergedIntoTheSpeech(t *testing.T) {
	speech := []Cue{{Start: 1, End: 4, Lines: []string{"Hallo."}}, {Start: 20, End: 22, Lines: []string{"Tschüss."}}}
	song := []Cue{{Start: 3.5, End: 9, Lines: []string{"Oh, Danny Junge"}}}
	got := Merge(speech, song, DefaultLayout())
	if len(got) != 3 || got[1].Lines[0] != "Oh, Danny Junge" || got[0].End >= got[1].Start || got[2].Start != 20 {
		t.Errorf("merged %v", got)
	}
}

func TestARecordingIsWrittenAsParagraphs(t *testing.T) {
	cues := []Cue{
		{Start: 1.2, End: 3, Lines: []string{"Hello there,", "how are you?"}},
		{Start: 3.5, End: 5, Lines: []string{"Fine."}},
		{Start: 3725, End: 3727, Lines: []string{"Later."}},
	}
	want := "[0:01] Hello there, how are you? Fine.\n\n[1:02:05] Later.\n"
	if got := Text(cues); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestALongTalkIsCutIntoParagraphsAtSentences(t *testing.T) {
	var cues []Cue
	for i := range 40 {
		cues = append(cues, Cue{Start: float64(i * 3), End: float64(i*3) + 2.5, Lines: []string{"This is one sentence of a long talk,", "and it goes on."}})
	}
	got := Text(cues)
	if n := strings.Count(got, "\n\n"); n < 2 {
		t.Fatalf("%d paragraph breaks in a long talk, want some:\n%s", n, got)
	}
	for _, p := range strings.Split(got, "\n\n") {
		if !strings.HasPrefix(p, "[") || !strings.HasSuffix(strings.TrimSpace(p), ".") {
			t.Errorf("a paragraph starts with its time and ends with a sentence: %q", p)
		}
	}
}
