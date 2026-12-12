// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/burnersen/SuperSubtitler-v2/internal/job"
)

// mediaFile is a video or audio file found by walkMedia.
type mediaFile struct {
	Path string
	Info os.FileInfo
}

// walkMedia finds every file the program takes below root, in name order.
// Unlike filepath.WalkDir it follows links to folders (a video folder
// linked into the home folder, a drive mounted somewhere else), also when
// root itself is a link; each real folder is read once, so a link back up
// does not loop. Hidden folders and unreadable ones are skipped.
func walkMedia(root string) []mediaFile {
	var out []mediaFile
	seen := map[string]bool{}
	var walk func(dir string)
	walk = func(dir string) {
		real, err := filepath.EvalSymlinks(dir)
		if err != nil || seen[real] {
			return
		}
		seen[real] = true
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), ".") {
				continue
			}
			p := filepath.Join(dir, e.Name())
			info, err := os.Stat(p) // follows links
			if err != nil {
				continue
			}
			if info.IsDir() {
				walk(p)
				continue
			}
			if info.Mode().IsRegular() && job.Takes(p) {
				out = append(out, mediaFile{Path: p, Info: info})
			}
		}
	}
	walk(root)
	return out
}
