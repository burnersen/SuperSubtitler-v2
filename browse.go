// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package main

// The folder browser of the web page: it shows the folders and videos of
// this computer, so no file is uploaded; the program reads them where they
// are (a server used over remote desktop has its videos on its own disks).

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/burnersen/SuperSubtitler-v2/internal/job"
)

type browseEntry struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	Size  int64  `json:"size,omitempty"`
	Done  bool   `json:"done,omitempty"`  // has subtitles already
	Made  bool   `json:"made,omitempty"`  // made by this program (.subbed.): shown, not chosen
	Audio bool   `json:"audio,omitempty"` // sound only (a recording): no video is made
}

type browseList struct {
	Path   string        `json:"path"`
	Parent string        `json:"parent"`
	Dirs   []browseEntry `json:"dirs"`
	Files  []browseEntry `json:"files"`
	Roots  []browseEntry `json:"roots"`
}

// browseRoots are the starting points: the home folder, and the drives on
// Windows or the root and the usual mount folders elsewhere.
func browseRoots() []browseEntry {
	var roots []browseEntry
	if home, err := os.UserHomeDir(); err == nil {
		roots = append(roots, browseEntry{Name: "Home", Path: home})
	}
	if runtime.GOOS == "windows" {
		for c := 'A'; c <= 'Z'; c++ {
			d := string(c) + `:\`
			if _, err := os.Stat(d); err == nil {
				roots = append(roots, browseEntry{Name: string(c) + ":", Path: d})
			}
		}
		return roots
	}
	roots = append(roots, browseEntry{Name: "/", Path: "/"})
	for _, d := range []string{"/home", "/mnt", "/media", "/srv"} {
		if entries, err := os.ReadDir(d); err == nil && len(entries) > 0 {
			roots = append(roots, browseEntry{Name: d, Path: d})
		}
	}
	return roots
}

// browse lists dir: its folders and the files the program takes. Hidden
// entries (a leading dot) are left out.
func browse(dir, outDir string) (browseList, error) {
	if dir == "" {
		if home, err := os.UserHomeDir(); err == nil {
			dir = home
		} else {
			dir = string(filepath.Separator)
		}
	}
	dir = cleanTypedPath(dir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		hint := "Check that it is there and that you may read it."
		if errors.Is(err, fs.ErrPermission) && runtime.GOOS != "windows" {
			hint = "A drive of another program (CryptBridge-v2, rclone, sshfs) can only be read by the user who connected it, not even by root. Start SuperSubtitler-v2 as that user."
		}
		return browseList{}, userError(err, "Cannot open the folder "+dir, hint)
	}
	l := browseList{Path: dir, Dirs: []browseEntry{}, Files: []browseEntry{}, Roots: browseRoots()}
	if parent := filepath.Dir(dir); parent != dir {
		l.Parent = parent
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		p := filepath.Join(dir, e.Name())
		isDir := e.IsDir()
		if e.Type()&os.ModeSymlink != 0 {
			if fi, err := os.Stat(p); err == nil {
				isDir = fi.IsDir()
			}
		}
		if isDir {
			l.Dirs = append(l.Dirs, browseEntry{Name: e.Name(), Path: p})
			continue
		}
		made := job.IsResult(p)
		if !made && !job.Takes(p) {
			continue
		}
		var size int64
		if fi, err := os.Stat(p); err == nil { // Stat: a linked video shows its own size
			size = fi.Size()
		}
		if made {
			l.Files = append(l.Files, browseEntry{Name: e.Name(), Path: p, Size: size, Made: true})
			continue
		}
		l.Files = append(l.Files, browseEntry{Name: e.Name(), Path: p, Size: size, Done: job.HasResults(p, outDir), Audio: job.IsAudio(p)})
	}
	less := func(list []browseEntry) func(i, j int) bool {
		return func(i, j int) bool { return strings.ToLower(list[i].Name) < strings.ToLower(list[j].Name) }
	}
	sort.Slice(l.Dirs, less(l.Dirs))
	sort.Slice(l.Files, less(l.Files))
	return l, nil
}

// cleanTypedPath tidies a path typed or pasted by the user: the quotes of
// Windows' "Copy as path", spaces around it, and a bare drive "D:", which
// Windows reads as the current folder of that drive, becomes "D:\".
func cleanTypedPath(p string) string {
	p = strings.TrimSpace(p)
	if len(p) >= 2 && (p[0] == '"' && p[len(p)-1] == '"' || p[0] == '\'' && p[len(p)-1] == '\'') {
		p = strings.TrimSpace(p[1 : len(p)-1])
	}
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		if home, err := os.UserHomeDir(); err == nil {
			p = filepath.Join(home, p[1:])
		}
	}
	if runtime.GOOS == "windows" && len(p) == 2 && p[1] == ':' {
		p += `\`
	}
	return filepath.Clean(p)
}
