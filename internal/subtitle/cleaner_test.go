// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package subtitle

import (
	"slices"
	"testing"
)

func TestAnOldListOfSuperSubtitler1IsTakenOver(t *testing.T) {
	old := "# SuperSubtitler\r\n; old comment\r\nuntertitel\r\nfunk, 2017\r\nZDF\r\nzdf\r\n\r\n=2017\r\n= ende. \r\n"
	anywhere, whole := Terms(old)
	if !slices.Equal(anywhere, []string{"untertitel", "funk, 2017", "ZDF"}) || !slices.Equal(whole, []string{"2017", "ende."}) {
		t.Fatalf("anywhere %q, whole %q", anywhere, whole)
	}
	c := ParseCleaner(old)
	kept := c.Filter([]Cue{{Lines: []string{"Ein Film vom zdf"}}, {Lines: []string{"2017"}}, {Lines: []string{"Im Jahr 2017"}}})
	if len(kept) != 1 || kept[0].Lines[0] != "Im Jahr 2017" {
		t.Fatalf("kept %v", kept)
	}
}

func TestTheWordListReadsBackAsItWasSaved(t *testing.T) {
	file := CleanerFile([]string{"ZDF", "funk, 2017", "#not a term", " "}, []string{"=2017", "ende."})
	anywhere, whole := Terms(file)
	if !slices.Equal(anywhere, []string{"ZDF", "funk, 2017"}) || !slices.Equal(whole, []string{"=2017", "ende."}) {
		t.Fatalf("anywhere %q, whole %q\n%s", anywhere, whole, file)
	}
	da, dw := Terms(DefaultCleanerFile)
	if got := CleanerFile(da, dw); got != DefaultCleanerFile {
		t.Fatalf("the default list does not read back the same:\n%s", got)
	}
}
