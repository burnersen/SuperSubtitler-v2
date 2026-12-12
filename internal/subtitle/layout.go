// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package subtitle

// The layout of subtitles, taken over from SuperSubtitler 0.4 where it was
// tuned on real films: sentence aware cues, two balanced lines, Chinese and
// Japanese broken between characters, dialogue as "- " lines.

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

func startsWithSpace(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return unicode.IsSpace(r)
}

// gluedScript: writing systems without spaces between words: Chinese,
// Japanese, Thai, Lao, Khmer, Myanmar. Their words are joined as they are;
// a space between them only where the engine itself put one (in Chinese
// subtitles a space stands for a short pause).
func gluedScript(r rune) bool {
	return breakableScript(r) || unicode.In(r, unicode.Thai, unicode.Lao, unicode.Khmer, unicode.Myanmar)
}

// breakableScript: a line may break between any two of these characters
// (Chinese characters, kana, CJK punctuation and full-width forms).
func breakableScript(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana) ||
		(r >= 0x3000 && r <= 0x303F) || (r >= 0xFF00 && r <= 0xFFEF)
}

// joinWord appends a word to text: with a space between words of spaced
// languages, without one between two words of a glued script.
func joinWord(text string, w wordTS) string {
	if text == "" {
		return w.text
	}
	last, _ := utf8.DecodeLastRuneInString(text)
	first, _ := utf8.DecodeRuneInString(w.text)
	if !w.space && gluedScript(last) && gluedScript(first) {
		return text + w.text
	}
	return text + " " + w.text
}

func runeLen(s string) int { return utf8.RuneCountInString(s) }

// groupCues packs words into cues. A cue ends on a long pause, when the voice
// changes, or when the next word would no longer fit the lines or the
// duration - then, if possible, not right there but after the last sentence
// end (or else the last comma) in it, so a subtitle does not close with the
// first words of the next sentence. It also ends after a sentence once it is
// half a line long: one sentence per subtitle reads best, while very short
// ones ("Yes. I know.") stay together.
func groupCues(words []wordTS, s Layout) []Cue {
	maxChars := s.MaxCharsPerLine * s.MaxLines
	maxDur := float64(s.MaxDurMs) / 1000.0
	gapSplit := float64(s.GapSplitMs) / 1000.0

	var cues []Cue
	var cur []wordTS
	emit := func(ws []wordTS) {
		if len(ws) == 0 {
			return
		}
		cues = append(cues, Cue{
			Start:   ws[0].start,
			End:     ws[len(ws)-1].end,
			Lines:   wrapText(joinWords(ws), s.MaxCharsPerLine, s.MaxLines),
			Speaker: ws[0].speaker,
		})
	}

	for _, w := range words {
		if len(cur) > 0 {
			last := cur[len(cur)-1]
			if w.start-last.end > gapSplit || w.speaker != last.speaker {
				emit(cur)
				cur = nil
			}
		}
		for len(cur) > 0 && (!fitsCue(joinWord(joinWords(cur), w), s) || w.end-cur[0].start > maxDur) {
			k := splitPoint(cur, maxChars)
			emit(cur[:k])
			cur = append([]wordTS{}, cur[k:]...)
		}
		cur = append(cur, w)
		if endsSentence(w.text) && runeLen(joinWords(cur)) >= s.MaxCharsPerLine/2 {
			emit(cur)
			cur = nil
		}
	}
	emit(cur)
	return cues
}

// fitsCue: text wraps into the allowed lines without any line growing too
// long (counting characters alone is not enough: words do not split).
func fitsCue(text string, s Layout) bool {
	if runeLen(text) > s.MaxCharsPerLine*s.MaxLines {
		return false
	}
	for _, l := range wrapText(text, s.MaxCharsPerLine, s.MaxLines) {
		if runeLen(l) > s.MaxCharsPerLine {
			return false
		}
	}
	return true
}

func joinWords(ws []wordTS) string {
	text := ""
	for _, w := range ws {
		text = joinWord(text, w)
	}
	return text
}

// splitPoint is where a cue that has grown too long is cut: after its last
// sentence end, or else after its last comma, as long as the first part keeps
// at least a third of the room; otherwise everything so far stays together.
func splitPoint(ws []wordTS, maxChars int) int {
	for _, ends := range []func(string) bool{endsSentence, endsClause} {
		for k := len(ws) - 1; k >= 1; k-- {
			if ends(ws[k-1].text) && runeLen(joinWords(ws[:k]))*3 >= maxChars {
				return k
			}
		}
	}
	return len(ws)
}

// endsSentence: the word closes a sentence (". ? ! …" and their CJK forms,
// also before a closing quote or bracket).
func endsSentence(word string) bool {
	return strings.ContainsAny(lastMark(word), ".?!…。？！")
}

// endsClause: the word closes a part of a sentence (comma, semicolon, colon,
// dash).
func endsClause(word string) bool {
	return strings.ContainsAny(lastMark(word), ",;:–—，；：、")
}

// lastMark is the word's last character that is not a closing quote or
// bracket.
func lastMark(word string) string {
	trimmed := strings.TrimRight(word, "\"'»«”’)]）」』")
	r, _ := utf8.DecodeLastRuneInString(trimmed)
	if r == utf8.RuneError {
		return ""
	}
	return string(r)
}

// dialoguePrefix starts each line of a subtitle shared by two speakers.
const dialoguePrefix = "- "

// mergeDialogue puts two short exchanges of different speakers into one
// subtitle, one "- " line each, the usual way (Netflix and others) to show a
// quick back-and-forth that would otherwise flash by as two tiny subtitles.
// Only when each is everything that voice says at that point (not the tail or
// start of a longer speech, which would read as a cut-off sentence), both fit
// on one line each (dash included), the subtitle may have two lines, the pause
// between them is no longer than the one that starts a new subtitle anyway,
// and together they stay within the longest display time.
func mergeDialogue(cues []Cue, s Layout) []Cue {
	if s.MaxLines < 2 {
		return cues
	}
	maxDur := float64(s.MaxDurMs) / 1000.0
	gapSplit := float64(s.GapSplitMs) / 1000.0
	fits := func(c Cue) bool {
		return c.Speaker != noSpeaker && len(c.Lines) == 1 &&
			len([]rune(dialoguePrefix+c.Lines[0])) <= s.MaxCharsPerLine
	}
	// continues: cue j carries on what cue i (right before it) said.
	continues := func(i, j int) bool {
		return i >= 0 && j < len(cues) && cues[i].Speaker == cues[j].Speaker &&
			cues[j].Start-cues[i].End <= gapSplit
	}
	var out []Cue
	for i := 0; i < len(cues); i++ {
		a := cues[i]
		if i+1 < len(cues) {
			b := cues[i+1]
			if fits(a) && fits(b) && a.Speaker != b.Speaker &&
				!continues(i-1, i) && !continues(i+1, i+2) &&
				b.Start-a.End <= gapSplit && b.End-a.Start <= maxDur {
				out = append(out, Cue{
					Start:   a.Start,
					End:     b.End,
					Lines:   []string{dialoguePrefix + a.Lines[0], dialoguePrefix + b.Lines[0]},
					Speaker: b.Speaker,
				})
				i++
				continue
			}
		}
		out = append(out, a)
	}
	return out
}

// enforceTiming applies minimum duration, minimum gap (anti-flicker) and a soft
// CPS cap by extending cue ends into available space.
func enforceTiming(cues []Cue, s Layout) {
	minDur := float64(s.MinDurMs) / 1000.0
	minGap := float64(s.MinGapMs) / 1000.0
	maxDur := float64(s.MaxDurMs) / 1000.0

	for i := range cues {
		if cues[i].End < cues[i].Start {
			cues[i].End = cues[i].Start
		}
		// Minimum duration.
		if cues[i].End-cues[i].Start < minDur {
			cues[i].End = cues[i].Start + minDur
		}
		// CPS: extend end to slow fast cues, bounded by maxDur.
		chars := float64(cueChars(cues[i]))
		if dur := cues[i].End - cues[i].Start; dur > 0 && chars/dur > s.MaxCPS {
			want := cues[i].Start + chars/s.MaxCPS
			if want > cues[i].Start+maxDur {
				want = cues[i].Start + maxDur
			}
			if want > cues[i].End {
				cues[i].End = want
			}
		}
		// Minimum gap to the next cue (trim, never overlap).
		if i+1 < len(cues) {
			limit := cues[i+1].Start - minGap
			if cues[i].End > limit {
				if limit > cues[i].Start {
					cues[i].End = limit
				} else {
					cues[i].End = cues[i].Start + 0.001
				}
			}
		}
	}
}

func cueChars(c Cue) int {
	n := 0
	for _, l := range c.Lines {
		n += len([]rune(l))
	}
	return n
}

// wrapText splits text into at most maxLines lines of at most perLine chars,
// balancing the two-line case for readability. Lines break at spaces, and in
// Chinese and Japanese between any two characters.
func wrapText(text string, perLine, maxLines int) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return []string{""}
	}
	if maxLines <= 1 || runeLen(text) <= perLine {
		return []string{text}
	}
	units := splitUnits(text)
	if maxLines == 2 {
		if l := balancedSplit(units, perLine); l != nil {
			return l
		}
	}
	// Greedy first-fit for the general case; nothing is ever dropped.
	var lines []string
	start := 0
	for i := 1; i < len(units); i++ {
		if runeLen(joinUnits(units[start:i+1])) > perLine {
			lines = append(lines, joinUnits(units[start:i]))
			start = i
		}
	}
	lines = append(lines, joinUnits(units[start:]))
	// Fold any overflow beyond maxLines into the last allowed line.
	if len(lines) > maxLines {
		head := append([]string{}, lines[:maxLines-1]...)
		tail := strings.Join(lines[maxLines-1:], " ")
		lines = append(head, tail)
	}
	return lines
}

// unit is the smallest piece a line may break before; space tells whether a
// space separates it from the unit before.
type unit struct {
	text  string
	space bool
}

// splitUnits cuts text at its spaces, and Chinese/Japanese runs into single
// characters. Punctuation stays with the character before it, so no line
// starts with "，" or "。".
func splitUnits(text string) []unit {
	var out []unit
	for _, field := range strings.Fields(text) {
		first := true
		for _, r := range field {
			n := len(out)
			glue := !first && n > 0 && (unicode.IsPunct(r) ||
				!breakableScript(r) && !breakableLast(out[n-1].text))
			if glue {
				out[n-1].text += string(r)
			} else {
				out = append(out, unit{text: string(r), space: first})
			}
			first = false
		}
	}
	if len(out) > 0 {
		out[0].space = false
	}
	return out
}

func breakableLast(s string) bool {
	r, _ := utf8.DecodeLastRuneInString(s)
	return breakableScript(r)
}

func joinUnits(units []unit) string {
	var b strings.Builder
	for i, u := range units {
		if i > 0 && u.space {
			b.WriteByte(' ')
		}
		b.WriteString(u.text)
	}
	return b.String()
}

// balancedSplit finds a two-line split minimising the longer line, where both
// lines fit perLine. A break at a space wins over one between two characters
// (in Chinese a space marks a pause, the natural place for the break).
// Returns nil if no split fits.
func balancedSplit(units []unit, perLine int) []string {
	for _, atSpaceOnly := range []bool{true, false} {
		best := -1
		bestScore := 1 << 30
		for i := 1; i < len(units); i++ {
			if atSpaceOnly && !units[i].space {
				continue
			}
			l1 := runeLen(joinUnits(units[:i]))
			l2 := runeLen(joinUnits(units[i:]))
			if l1 > perLine || l2 > perLine {
				continue
			}
			score := l1
			if l2 > l1 {
				score = l2
			}
			// A line that ends where the sentence pauses reads more easily:
			// worth a few characters of balance.
			first := units[i-1].text
			if endsSentence(first) {
				score -= 8
			} else if endsClause(first) {
				score -= 5
			}
			if score < bestScore {
				bestScore = score
				best = i
			}
		}
		if best >= 0 {
			return []string{joinUnits(units[:best]), joinUnits(units[best:])}
		}
	}
	return nil
}

// Render writes cues as an SRT file.
func Render(cues []Cue) string {
	var b strings.Builder
	idx := 1
	for _, c := range cues {
		text := strings.TrimSpace(strings.Join(c.Lines, "\n"))
		if text == "" {
			continue
		}
		fmt.Fprintf(&b, "%d\n%s --> %s\n%s\n\n", idx, srtTime(c.Start), srtTime(c.End), text)
		idx++
	}
	return b.String()
}

func srtTime(sec float64) string {
	if sec < 0 {
		sec = 0
	}
	total := int(math.Round(sec * 1000)) // 1.352 is 1.35199… as a float
	ms := total % 1000
	total /= 1000
	s := total % 60
	total /= 60
	m := total % 60
	h := total / 60
	return fmt.Sprintf("%02d:%02d:%02d,%03d", h, m, s, ms)
}

// cleanText strips engine artefacts and collapses whitespace in a single token
// or segment string.
func cleanText(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == '\u200b' || r == '\ufeff' || r == '\u00a0' {
			return -1
		}
		if r < 0x20 && r != '\n' {
			return ' '
		}
		return r
	}, s)
	return strings.TrimSpace(strings.Join(strings.Fields(s), " "))
}

// Merge puts two sets of subtitles of one track together in time order (the
// speech and a song in another language, laid out apart). Where one would
// still show when the next starts, it ends a short gap before.
func Merge(a, b []Cue, s Layout) []Cue {
	out := append(slices.Clone(a), b...)
	slices.SortStableFunc(out, func(x, y Cue) int { return cmp.Compare(x.Start, y.Start) })
	minGap := float64(s.MinGapMs) / 1000.0
	for i := 0; i+1 < len(out); i++ {
		if limit := out[i+1].Start - minGap; out[i].End > limit {
			out[i].End = max(limit, out[i].Start)
		}
	}
	return out
}

// Without leaves out the subtitles that are mostly within the time of one
// of the others.
func Without(cues, others []Cue) []Cue {
	return slices.DeleteFunc(slices.Clone(cues), func(c Cue) bool {
		mid := (c.Start + c.End) / 2
		return slices.ContainsFunc(others, func(o Cue) bool { return mid >= o.Start && mid <= o.End })
	})
}

// Text renders cues as plain text to read, for recordings without a
// picture: one paragraph per part of speech, each with the time it starts
// at ([1:02:03]). A pause of at least 2 s starts the next paragraph, and
// so does the end of a sentence once a paragraph is long.
func Text(cues []Cue) string {
	var b strings.Builder
	last, para, prev := -1.0, 0, ""
	for _, c := range cues {
		text := strings.TrimSpace(strings.Join(c.Lines, " "))
		if text == "" {
			continue
		}
		switch {
		case last < 0:
			b.WriteString(textTime(c.Start) + " ")
		case c.Start-last >= 2 || (para >= 600 && sentenceEnd(prev)):
			b.WriteString("\n\n" + textTime(c.Start) + " ")
			para = 0
		default:
			b.WriteString(" ")
		}
		b.WriteString(text)
		last, prev, para = c.End, text, para+len(text)+1
	}
	if b.Len() > 0 {
		b.WriteString("\n")
	}
	return b.String()
}

func sentenceEnd(s string) bool {
	return strings.HasSuffix(s, ".") || strings.HasSuffix(s, "?") || strings.HasSuffix(s, "!") || strings.HasSuffix(s, "…")
}

func textTime(sec float64) string {
	total := int(max(sec, 0))
	h, m, s := total/3600, total/60%60, total%60
	if h > 0 {
		return fmt.Sprintf("[%d:%02d:%02d]", h, m, s)
	}
	return fmt.Sprintf("[%d:%02d]", m, s)
}
