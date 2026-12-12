// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package subtitle

// Subtitles in another language, with the same times (taken over from
// SuperSubtitler 1, Translate.go). The model needs context and a subtitle
// often holds half a sentence: the text of consecutive subtitles up to a
// sentence end is translated as one unit, and the translation is shared out
// over those subtitles again in the proportions of the original. The two
// lines of a dialogue subtitle ("- ") are translated each on its own and
// keep their dashes.

import "strings"

// Unit is one piece of text translated as a whole: consecutive cues up to
// a sentence end, or one line of a dialogue cue (line >= 0).
type Unit struct {
	cues []int
	line int
	Text string
}

// maxUnitCues bounds a unit when no sentence end comes (a long run-on).
const maxUnitCues = 4

func isDialogue(c Cue) bool {
	return len(c.Lines) == 2 && strings.HasPrefix(c.Lines[0], dialoguePrefix) && strings.HasPrefix(c.Lines[1], dialoguePrefix)
}

func cueText(c Cue) string {
	text := ""
	for _, l := range c.Lines {
		text = joinWord(text, wordTS{text: l})
	}
	return text
}

// Units splits the cues into the pieces that are translated.
func Units(cues []Cue) []Unit {
	var units []Unit
	var open []int
	flush := func() {
		if len(open) == 0 {
			return
		}
		text := ""
		for _, i := range open {
			text = joinWord(text, wordTS{text: cueText(cues[i])})
		}
		units = append(units, Unit{cues: open, line: -1, Text: text})
		open = nil
	}
	for i, c := range cues {
		if isDialogue(c) {
			flush()
			for l, line := range c.Lines {
				units = append(units, Unit{cues: []int{i}, line: l, Text: strings.TrimPrefix(line, dialoguePrefix)})
			}
			continue
		}
		if len(open) > 0 && cues[open[len(open)-1]].Speaker != c.Speaker {
			flush()
		}
		open = append(open, i)
		if endsSentence(cueText(c)) || len(open) >= maxUnitCues {
			flush()
		}
	}
	flush()
	return units
}

// distribute cuts text into len(weights) parts whose lengths follow the
// weights, at word (or, in Chinese and Japanese, character) boundaries; near
// the ideal point a cut after punctuation is preferred, and a cut that leaves
// a part longer than capacity characters (0 = no limit) is avoided.
func distribute(text string, weights []int, capacity int) []string {
	parts := make([]string, len(weights))
	units := splitUnits(text)
	if len(weights) == 1 || len(units) == 0 {
		parts[0] = text
		return parts
	}
	total := 0
	for _, w := range weights {
		total += w
	}
	lengths := make([]int, len(units)) // characters up to and including unit i
	n := 0
	for i, u := range units {
		n += runeLen(u.text)
		if i > 0 && u.space {
			n++
		}
		lengths[i] = n
	}
	start, acc := 0, 0
	for p := 0; p < len(weights)-1; p++ {
		acc += weights[p]
		ideal := float64(n) * float64(acc) / float64(total)
		best, bestScore := -1, 1e18
		// leave at least one unit for every part still to come
		for k := start; k < len(units)-(len(weights)-1-p); k++ {
			score := abs(float64(lengths[k]) - ideal)
			// A cut at a comma or sentence end within 25 % of the text from
			// the ideal point beats an exact one in mid-phrase.
			if (endsSentence(units[k].text) || endsClause(units[k].text)) && score <= float64(n)*0.25 {
				score -= float64(n) * 0.25
			}
			if capacity > 0 {
				before := 0
				if start > 0 {
					before = lengths[start-1] + 1
				}
				left := len(weights) - 1 - p
				if lengths[k]-before > capacity || n-lengths[k] > left*capacity {
					score += float64(n)
				}
			}
			if score < bestScore {
				best, bestScore = k, score
			}
		}
		if best < start {
			break
		}
		parts[p] = joinUnits(units[start : best+1])
		start = best + 1
	}
	parts[len(weights)-1] = joinUnits(units[start:])
	return parts
}

func abs(f float64) float64 {
	if f < 0 {
		return -f
	}
	return f
}

// wrapTranslation wraps translated text. A translation is often longer than
// the original (German some 20-30 % over English) while the time is the
// same: rather one line more than lines running off the limit.
func wrapTranslation(text string, s Layout) []string {
	for lines := s.MaxLines; lines <= s.MaxLines+1; lines++ {
		l := wrapText(text, s.MaxCharsPerLine, lines)
		fits := true
		for _, line := range l {
			if runeLen(line) > s.MaxCharsPerLine {
				fits = false
			}
		}
		if fits {
			return l
		}
	}
	return wrapText(text, s.MaxCharsPerLine, s.MaxLines+1)
}

// ApplyTranslations builds the translated cues: same times, new lines. out
// holds the translation of every unit, in order.
func ApplyTranslations(cues []Cue, units []Unit, out []string, s Layout) []Cue {
	return applyTranslations(cues, units, out, s, false)
}

// ApplyTranslationsKeepTimes is ApplyTranslations for subtitles that were
// there already (a track of the video, an .srt): their times are kept
// exactly as they are.
func ApplyTranslationsKeepTimes(cues []Cue, units []Unit, out []string, s Layout) []Cue {
	return applyTranslations(cues, units, out, s, true)
}

func applyTranslations(cues []Cue, units []Unit, out []string, s Layout, keepTimes bool) []Cue {
	res := make([]Cue, len(cues))
	for i, c := range cues {
		res[i] = Cue{Start: c.Start, End: c.End, Speaker: c.Speaker}
	}
	for u, unit := range units {
		if u >= len(out) {
			break
		}
		text := strings.TrimSpace(out[u])
		if unit.line >= 0 {
			res[unit.cues[0]].Lines = append(res[unit.cues[0]].Lines, dialoguePrefix+text)
			continue
		}
		weights := make([]int, len(unit.cues))
		for k, ci := range unit.cues {
			weights[k] = runeLen(cueText(cues[ci])) + 1
		}
		for k, part := range distribute(text, weights, s.MaxCharsPerLine*s.MaxLines) {
			res[unit.cues[k]].Lines = wrapTranslation(part, s)
		}
	}
	var kept []Cue
	for _, c := range res {
		if strings.TrimSpace(strings.Join(c.Lines, "")) != "" {
			kept = append(kept, c)
		}
	}
	if !keepTimes {
		enforceTiming(kept, s)
	}
	return kept
}
