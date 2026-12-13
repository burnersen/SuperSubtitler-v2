// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package job

// Translations of a made track, of the parts in other languages, and the
// Original track with every part as it was heard.

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"

	"github.com/burnersen/SuperSubtitler-v2/internal/engine"
	"github.com/burnersen/SuperSubtitler-v2/internal/lang"
	"github.com/burnersen/SuperSubtitler-v2/internal/subtitle"
)

// translate makes the subtitles of every language of s.TranslateTo that is
// not spoken in the file already, from one of the made tracks: English
// when there is one (the model translates from English best), else the
// first.
func (r *Runner) translate(ctx context.Context, s Settings, made []madeTrack, emit func(Event)) ([]madeTrack, error) {
	have := map[string]bool{}
	src := made[0]
	for _, m := range made {
		have[m.lang] = true
		if m.lang == "en" && src.lang != "en" {
			src = m
		}
	}
	var targets []string
	for _, to := range s.TranslateTo {
		if to = lang.Code(to); to != "" && !have[to] && !slices.Contains(targets, to) {
			targets = append(targets, to)
		}
	}
	if len(targets) == 0 {
		return nil, nil
	}
	emit(Event{Stage: StagePrepare, Text: "Getting the translator ready"})
	exe, model, err := r.RT.Translator(ctx)
	if err != nil {
		return nil, err
	}
	tr := &engine.Translator{Path: exe, Model: model, Threads: r.Threads, NoGPU: r.NoGPU, Log: logWriter{r.Log}}
	units := subtitle.Units(src.cues)
	texts := make([]string, len(units))
	for i, u := range units {
		texts[i] = u.Text
	}
	var out []madeTrack
	for k, to := range targets {
		text := fmt.Sprintf("Translating the subtitles into %s", lang.Name(to, false))
		emit(Event{Stage: StageTranslate, Track: k + 1, Tracks: len(targets), Lang: to, Text: text})
		lines, err := tr.Translate(ctx, to, texts, func(done int) {
			emit(Event{Stage: StageTranslate, Track: k + 1, Tracks: len(targets), Lang: to, Percent: float64(done) * 100 / float64(len(texts)), Text: text})
		})
		if err != nil {
			return nil, err
		}
		r.Log.Info("translated", "from", src.lang, "to", to, "units", len(units))
		apply := subtitle.ApplyTranslations
		if s.Layout.KeepTimes {
			apply = subtitle.ApplyTranslationsKeepTimes
		}
		cues := apply(src.cues, units, lines, s.Layout)
		if h := src.heard[to]; len(h) > 0 {
			// A part that was in this language is taken as it was heard,
			// not translated there and back (a German song in an English film).
			cues = subtitle.Merge(subtitle.Without(cues, h), h, s.Layout)
		}
		out = append(out, madeTrack{lang: to, cues: cues})
	}
	return out, nil
}

// translateOther translates the parts in another language than the
// track's (an English song in a German film) into the track's language,
// with their times. Sung words come with long pauses, so these parts are
// laid out as in the music mode. Without the translator they stay as they
// were heard, and note says so.
func (r *Runner) translateOther(ctx context.Context, s Settings, out *engine.Result, cues []subtitle.Cue, to string, emit func(Event)) (_ []subtitle.Cue, heard map[string][]subtitle.Cue, note string, _ error) {
	own := *out
	own.Segments = nil
	others := map[string]*engine.Result{}
	from := ""
	for _, seg := range out.Segments {
		if seg.Lang == "" || seg.Lang == to {
			own.Segments = append(own.Segments, seg)
			continue
		}
		if others[seg.Lang] == nil {
			o := *out
			o.Segments = nil
			others[seg.Lang] = &o
		}
		others[seg.Lang].Segments = append(others[seg.Lang].Segments, seg)
		from = seg.Lang
	}
	if len(others) == 0 {
		return cues, nil, "", nil
	}
	music := s
	music.ForMusic()
	heard = map[string][]subtitle.Cue{}
	var part []subtitle.Cue
	for l, o := range others {
		heard[l] = s.Cleaner.Filter(subtitle.Build(o, music.Layout))
		part = subtitle.Merge(part, heard[l], s.Layout)
	}
	if len(part) == 0 {
		return cues, nil, "", nil
	}
	if len(others) > 1 {
		from = "other languages"
	} else {
		from = lang.Name(from, false)
	}
	cues = s.Cleaner.Filter(subtitle.Build(&own, s.Layout))
	text := fmt.Sprintf("Translating the parts in %s into %s", from, lang.Name(to, false))
	emit(Event{Stage: StageTranslate, Lang: to, Text: text})
	exe, model, err := r.RT.Translator(ctx)
	if err == nil {
		tr := &engine.Translator{Path: exe, Model: model, Threads: r.Threads, NoGPU: r.NoGPU, Log: logWriter{r.Log}}
		units := subtitle.Units(part)
		texts := make([]string, len(units))
		for i, u := range units {
			texts[i] = u.Text
		}
		var lines []string
		if lines, err = tr.Translate(ctx, to, texts, func(done int) {
			emit(Event{Stage: StageTranslate, Lang: to, Percent: float64(done) * 100 / float64(len(texts)), Text: text})
		}); err == nil {
			r.Log.Info("translated parts in another language", "from", from, "to", to, "subtitles", len(part))
			part = subtitle.ApplyTranslationsKeepTimes(part, units, lines, s.Layout)
		}
	}
	if err != nil {
		if ctx.Err() != nil {
			return nil, nil, "", ctx.Err()
		}
		r.Log.Warn("parts in another language are not translated", "err", err)
		note = fmt.Sprintf("%d subtitles in %s are not translated (%v)", len(part), from, err)
	}
	return subtitle.Merge(cues, part, s.Layout), heard, note, nil
}

// originalCues is the track as it was heard: the parts in the track's
// language as they are, the others in theirs (laid out as sung, as
// translateOther does).
func originalCues(s Settings, out *engine.Result, own string, heard map[string][]subtitle.Cue) []subtitle.Cue {
	mine := *out
	mine.Segments = nil
	for _, seg := range out.Segments {
		if seg.Lang == "" || seg.Lang == own {
			mine.Segments = append(mine.Segments, seg)
		}
	}
	cues := s.Cleaner.Filter(subtitle.Build(&mine, s.Layout))
	for _, l := range slices.Sorted(maps.Keys(heard)) {
		cues = subtitle.Merge(cues, heard[l], s.Layout)
	}
	return cues
}

// originalLangs names the languages of an original track: "German, English".
func originalLangs(own string, heard map[string][]subtitle.Cue) string {
	names := []string{lang.Name(own, false)}
	for _, l := range slices.Sorted(maps.Keys(heard)) {
		if len(heard[l]) > 0 {
			names = append(names, lang.Name(l, false))
		}
	}
	return strings.Join(names, ", ")
}

// dropForeignNoise drops parts the engine heard "in another language"
// that are not speech in it: moaning, laughing or music taken for French
// or Turkish in an English film. A run of such parts (pieces of one
// language less than 5 s apart) counts only with real sentences in it:
// at least 5 different words the model is fairly sure of, or 3 it is very
// sure of. Otherwise it goes: its text was noise in either language.
func (r *Runner) dropForeignNoise(segs []engine.Segment, path string) []engine.Segment {
	drop := make([]bool, len(segs))
	for i := 0; i < len(segs); {
		if segs[i].Lang == "" {
			i++
			continue
		}
		j := i + 1
		for j < len(segs) && segs[j].Lang == segs[i].Lang && segs[j].T0-segs[j-1].T1 < 5000 {
			j++
		}
		if words, sure := foreignWords(segs[i:j]); !(words >= 5 && sure >= 0.6 || words >= 3 && sure >= 0.85) {
			r.Log.Info("other language dropped as noise", "file", path, "lang", segs[i].Lang, "from_s", segs[i].T0/1000, "to_s", segs[j-1].T1/1000, "words", words, "sure", fmt.Sprintf("%.2f", sure))
			for k := i; k < j; k++ {
				drop[k] = true
			}
		}
		i = j
	}
	var kept []engine.Segment
	for i, sg := range segs {
		if !drop[i] {
			kept = append(kept, sg)
		}
	}
	return kept
}

// foreignWords counts the different words of segs (letters only, any
// case) and the model's mean certainty over their tokens.
func foreignWords(segs []engine.Segment) (words int, sure float64) {
	seen := map[string]bool{}
	var sum float64
	n := 0
	for _, sg := range segs {
		var text strings.Builder
		for _, t := range sg.Tokens {
			if len(t.Bytes) == 0 || t.Bytes[0] == '[' {
				continue
			}
			text.Write(t.Bytes)
			sum += t.P
			n++
		}
		for _, w := range strings.FieldsFunc(strings.ToLower(text.String()), func(c rune) bool { return !unicode.IsLetter(c) }) {
			seen[w] = true
		}
	}
	if n == 0 {
		return 0, 0
	}
	return len(seen), sum / float64(n)
}
