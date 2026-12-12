// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package media

import "sort"

// Track is one audio track as the choice sees it.
type Track struct {
	Ordinal int     // 0:a:N
	Stream  Stream  // what ffprobe said
	Lang    string  // detected, else the tag, else ""
	Sure    float64 // how sure the detection was (0..1); 0 when not detected
	Channel int     // the channel that carries the speech; -1 the usual mix
}

// Better says whether a should be preferred over b of the same language:
// no commentary, then a centre channel (dialogue on its own), then a
// lossless format, then the higher bit rate, then the first one.
func Better(a, b Track) bool {
	if a.Stream.SideTrack() != b.Stream.SideTrack() {
		return !a.Stream.SideTrack()
	}
	if a.Stream.HasCentre() != b.Stream.HasCentre() {
		return a.Stream.HasCentre()
	}
	if a.Stream.Lossless() != b.Stream.Lossless() {
		return a.Stream.Lossless()
	}
	if a.Stream.bitRate() != b.Stream.bitRate() {
		return a.Stream.bitRate() > b.Stream.bitRate()
	}
	return a.Ordinal < b.Ordinal
}

// BestPerLanguage suggests one track per language, in the order of the
// file: the best of each language, never a commentary when the language
// has another track. Tracks of unknown language count as one language.
func BestPerLanguage(tracks []Track) []int {
	best := map[string]Track{}
	for _, t := range tracks {
		if cur, ok := best[t.Lang]; !ok || Better(t, cur) {
			best[t.Lang] = t
		}
	}
	var out []int
	for _, t := range best {
		if t.Stream.SideTrack() && len(tracks) > 1 {
			// A language that only has a commentary: left out.
			continue
		}
		out = append(out, t.Ordinal)
	}
	if len(out) == 0 && len(tracks) > 0 {
		out = []int{tracks[0].Ordinal}
	}
	sort.Ints(out)
	return out
}
