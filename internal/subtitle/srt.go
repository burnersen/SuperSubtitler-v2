// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package subtitle

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	srtTimes   = regexp.MustCompile(`^\s*(\d+):(\d{1,2}):(\d{1,2})[,.](\d{1,3})\s*-->\s*(\d+):(\d{1,2}):(\d{1,2})[,.](\d{1,3})`)
	markupTags = regexp.MustCompile(`<[^>]*>|\{\\[^}]*\}`)
)

// ParseSRT reads SRT text (as FFmpeg writes it from any text subtitle
// track) into cues. Formatting like <i> and {\an8} is dropped: the
// translation could not keep it at the right words anyway.
func ParseSRT(text string) []Cue {
	text = strings.TrimPrefix(text, "\ufeff")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	lines := strings.Split(text, "\n")
	var cues []Cue
	for i := 0; i < len(lines); i++ {
		m := srtTimes.FindStringSubmatch(lines[i])
		if m == nil {
			continue
		}
		c := Cue{Start: srtSeconds(m[1:5]), End: srtSeconds(m[5:9]), Speaker: noSpeaker}
		for i+1 < len(lines) && strings.TrimSpace(lines[i+1]) != "" {
			i++
			if l := strings.TrimSpace(markupTags.ReplaceAllString(lines[i], "")); l != "" {
				c.Lines = append(c.Lines, l)
			}
		}
		if len(c.Lines) > 0 && c.End > c.Start {
			cues = append(cues, c)
		}
	}
	return cues
}

func srtSeconds(p []string) float64 {
	h, _ := strconv.Atoi(p[0]) // ignore: the pattern has digits only
	m, _ := strconv.Atoi(p[1])
	s, _ := strconv.Atoi(p[2])
	ms, _ := strconv.Atoi((p[3] + "00")[:3])
	return float64(h*3600+m*60+s) + float64(ms)/1000
}
