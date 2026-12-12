// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package engine

import (
	"slices"
	"testing"
)

func TestDTWPresetFollowsTheModelFile(t *testing.T) {
	for name, want := range map[string]string{
		"/m/ggml-large-v3-turbo-q8_0.bin": "turbo",
		"ggml-large-v3-q5_0.bin":          "large-v3",
		"ggml-small-q8_0.bin":             "small",
		"ggml-small.en.bin":               "small.en",
		"my-own-model.bin":                "",
	} {
		if got := DTWPreset(name); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
}

func TestParseResultReadsTheAlignedTimes(t *testing.T) {
	r, err := parseResult([]byte(`{"language":"en","segments":[{"t0":0,"t1":900,"no_speech":0.1,"text":" Hi.","tokens":[
		{"t0":10,"t1":300,"td":250,"p":0.9,"hex":"204869"},{"t0":300,"t1":400,"p":0.9,"hex":"2e"}]}],"speech":[[0,900]]}`))
	if err != nil {
		t.Fatal(err)
	}
	tk := r.Segments[0].Tokens
	if tk[0].TD != 250 || tk[1].TD != -1 || string(tk[0].Bytes) != " Hi" || len(r.Speech) != 1 {
		t.Fatalf("%+v", r)
	}
}

func TestTranslatorLinesAreCounted(t *testing.T) {
	got, err := parseLines("Hallo\r\n\r\nWelt\r\n", 3)
	if err != nil || len(got) != 3 || got[0] != "Hallo" || got[1] != "" || got[2] != "Welt" {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := parseLines("a\n", 2); err == nil {
		t.Fatal("a missing line was not noticed")
	}
}

func TestSentencesAreTranslatedOneByOne(t *testing.T) {
	cases := map[string][]string{
		"Well, hello, Jim. Well, hello, Hildy.": {"Well, hello, Jim.", "Well, hello, Hildy."},
		"Mr. Burns is here! Is he?":             {"Mr. Burns is here!", "Is he?"},
		"I met J. Smith today":                  {"I met J. Smith today"},
		`He said "no." Then he left`:            {`He said "no."`, "Then he left"},
		"Wait...  what?":                        {"Wait...", "what?"},
		"   ":                                   nil,
	}
	for in, want := range cases {
		if got := Sentences(in); !slices.Equal(got, want) {
			t.Errorf("Sentences(%q) = %q, want %q", in, got, want)
		}
	}
}
