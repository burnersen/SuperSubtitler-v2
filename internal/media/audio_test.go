// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package media

import (
	"strings"
	"testing"
)

func TestMonoFilterTakesTheCentreWhereTheVoicesAre(t *testing.T) {
	cases := []struct {
		layout   string
		channels int
		want     string
	}{
		{"5.1(side)", 6, "FC"},
		{"6.1", 7, "FC"},
		{"7.1", 8, "FC"},
		{"", 6, "c2"},         // no layout: FFmpeg's standard 5.1
		{"6.0(front)", 6, ""}, // no centre: the plain mix
		{"stereo", 2, ""},
		{"quad", 4, ""},
	}
	for _, c := range cases {
		f := MonoFilter(Stream{ChannelLayout: c.layout, Channels: c.channels}, -1)
		if c.want == "" {
			if strings.Contains(f, "pan=") {
				t.Errorf("%s: %q should be the plain mix", c.layout, f)
			}
			continue
		}
		if !strings.Contains(f, "1.0*"+c.want) {
			t.Errorf("%s: %q does not take %s in full", c.layout, f, c.want)
		}
	}
	if f := MonoFilter(Stream{ChannelLayout: "5.1", Channels: 6}, 3); !strings.Contains(f, "c0=c3") {
		t.Errorf("a chosen channel: %q", f)
	}
}

func TestBetterPrefersTheCentreAndLossless(t *testing.T) {
	stereo := Track{Ordinal: 0, Stream: Stream{ChannelLayout: "stereo", Channels: 2, CodecName: "aac", BitRate: "640000"}}
	ac3 := Track{Ordinal: 1, Stream: Stream{ChannelLayout: "5.1(side)", Channels: 6, CodecName: "ac3", BitRate: "448000"}}
	truehd := Track{Ordinal: 2, Stream: Stream{ChannelLayout: "7.1", Channels: 8, CodecName: "truehd"}}
	if !Better(ac3, stereo) || !Better(truehd, ac3) || Better(stereo, truehd) {
		t.Fatal("order should be TrueHD 7.1, AC3 5.1, AAC stereo")
	}
}

func TestMuxKeepsOnlyTheWantedSubtitles(t *testing.T) {
	src := &Info{Path: "in.mkv", Streams: []Stream{
		{Index: 0, CodecType: "video"}, {Index: 1, CodecType: "audio"}, {Index: 2, CodecType: "audio"},
		{Index: 3, CodecType: "subtitle", Tags: map[string]string{"language": "ger"}},
		{Index: 4, CodecType: "subtitle", Tags: map[string]string{"language": "fre"}},
	}}
	subs := []Subtitle{{Path: "a.en.srt", Lang: "en"}, {Path: "a.es.srt", Lang: "es"}}
	join := func(k Keep) string { return strings.Join(MuxArgs(src, subs, k, false, "out.mkv"), " ") }

	all := join(Keep{})
	if strings.Contains(all, "-map -0:") || !strings.Contains(all, "-i a.es.srt") {
		t.Fatalf("all: %s", all)
	}
	onlyNew := join(ParseKeep("new"))
	if !strings.Contains(onlyNew, "-map -0:3") || !strings.Contains(onlyNew, "-map -0:4") || strings.Contains(onlyNew, "-map -0:1") {
		t.Fatalf("new: %s", onlyNew)
	}
	langs := join(ParseKeep("de,en"))
	if strings.Contains(langs, "-map -0:3") || !strings.Contains(langs, "-map -0:4") || strings.Contains(langs, "a.es.srt") ||
		!strings.Contains(langs, "-metadata:s:s:1 language=eng") {
		t.Fatalf("de,en: %s", langs)
	}
}

func TestTheOriginalTrackGoesInWithAnyLanguageChoice(t *testing.T) {
	src := &Info{Path: "in.mkv", Streams: []Stream{{Index: 0, CodecType: "video"}, {Index: 1, CodecType: "audio"}}}
	subs := []Subtitle{{Path: "a.de.srt", Lang: "de"}, {Path: "a.original.srt", Lang: "mul"}, {Path: "a.fr.srt", Lang: "fr"}}
	got := strings.Join(MuxArgs(src, ParseKeep("de").Subs(subs), ParseKeep("de"), false, "out.mkv"), " ")
	if !strings.Contains(got, "-i a.original.srt") || !strings.Contains(got, "language=mul") || strings.Contains(got, "a.fr.srt") {
		t.Fatalf("%s", got)
	}
}
