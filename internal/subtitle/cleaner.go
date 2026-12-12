// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package subtitle

import "strings"

// Cleaner drops subtitles that are ads or text the model made up (it has
// learned them from subtitles on the internet). The user controls every
// term in a plain text file; nothing is hard-coded.
type Cleaner struct {
	substr []string
	exact  []string
}

// cleanerHead explains the term list at the top of the file.
const cleanerHead = `# SuperSubtitler-v2: subtitle cleaner
#
# One term per line, upper and lower case do not matter. Lines starting with
# # are comments. Delete this file to get these defaults back.
#
# A line without a mark removes every subtitle that contains the term
# anywhere: "2017" also removes "Im Jahr 2017".
# A line starting with = removes a subtitle only when its whole text is
# exactly the term: "=2017" removes "2017" but keeps "Im Jahr 2017".
#
# Nothing is built in: the program removes only what this file lists. The
# speech model has learned such lines from subtitles on the internet and
# sometimes writes them into silence or music.
`

// DefaultCleanerFile is the text of a new term list.
const DefaultCleanerFile = cleanerHead + `
untertitel
funk, 2017
uebersetzung von
übersetzung
whisper
amara.org
©
copyright
produktion:
produziert von
[musik]

=2016
=2017
=2018
=2019
=2020
=2021
=2022
=2023
=2024
=2025
=2026
=ende.
`

// ParseCleaner reads a term list.
func ParseCleaner(text string) Cleaner {
	var c Cleaner
	anywhere, whole := Terms(text)
	for _, t := range anywhere {
		c.substr = append(c.substr, strings.ToLower(t))
	}
	for _, t := range whole {
		c.exact = append(c.exact, strings.ToLower(t))
	}
	return c
}

// Terms gives the terms of a list as written, without doubles: anywhere
// matches a term anywhere in a subtitle, whole (a line with =) only the
// whole subtitle. The lists of SuperSubtitler 1 read the same.
func Terms(text string) (anywhere, whole []string) {
	seen := map[string]bool{}
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		term, exact := strings.CutPrefix(line, "=")
		term = strings.TrimSpace(term)
		key := strings.ToLower(term)
		if exact {
			key = "=" + key
		}
		if term == "" || seen[key] {
			continue
		}
		seen[key] = true
		if exact {
			whole = append(whole, term)
		} else {
			anywhere = append(anywhere, term)
		}
	}
	return anywhere, whole
}

// CleanerFile writes a term list with its explanation at the top. A term
// the file cannot hold (one that starts with # or ;, which would read as a
// comment, or = for anywhere) is left out.
func CleanerFile(anywhere, whole []string) string {
	var b strings.Builder
	b.WriteString(cleanerHead)
	b.WriteString("\n")
	for _, t := range anywhere {
		if t = strings.TrimSpace(strings.ReplaceAll(t, "\n", " ")); t != "" && !strings.ContainsAny(t[:1], "#;=") {
			b.WriteString(t + "\n")
		}
	}
	if len(whole) > 0 {
		b.WriteString("\n")
	}
	for _, t := range whole {
		if t = strings.TrimSpace(strings.ReplaceAll(t, "\n", " ")); t != "" && !strings.ContainsAny(t[:1], "#;") {
			b.WriteString("=" + t + "\n")
		}
	}
	return b.String()
}

// Filter drops the cues a term matches.
func (c Cleaner) Filter(cues []Cue) []Cue {
	var kept []Cue
	for _, q := range cues {
		if !c.matches(q.Lines) {
			kept = append(kept, q)
		}
	}
	return kept
}

func (c Cleaner) matches(lines []string) bool {
	joined := strings.ToLower(strings.TrimSpace(strings.Join(lines, " ")))
	if joined == "" {
		return false
	}
	for _, e := range c.exact {
		if joined == e {
			return true
		}
	}
	for _, s := range c.substr {
		if strings.Contains(joined, s) {
			return true
		}
	}
	return false
}
