// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package main

// The watched folder: every video that lands there (also in folders inside
// it) gets subtitles by itself while the program runs. The folder is looked
// through every few seconds, no file system events: they miss files on
// network drives and in folders copied in as a whole. A file is taken only
// when its size stayed the same for a while, so a copy that is still
// running is not read half.

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/burnersen/SuperSubtitler-v2/internal/job"
)

const (
	watchEvery = 10 * time.Second
	watchQuiet = 30 * time.Second // unchanged this long before a file is taken
)

type watchSeen struct {
	size int64
	mod  time.Time
	at   time.Time // when this size was seen first
}

// watcher looks through folder() again and again; a "" folder is off.
type watcher struct {
	folder func() (dir, outDir string)
	q      *queue
	seen   map[string]watchSeen
	now    func() time.Time
}

func newWatcher(folder func() (string, string), q *queue) *watcher {
	return &watcher{folder: folder, q: q, seen: map[string]watchSeen{}, now: time.Now}
}

func (w *watcher) run(ctx context.Context) {
	t := time.NewTicker(watchEvery)
	defer t.Stop()
	for {
		w.scan()
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// scan is one look through the folder.
func (w *watcher) scan() {
	dir, outDir := w.folder()
	if dir == "" {
		clear(w.seen)
		return
	}
	now := w.now()
	present := map[string]bool{}
	var ready []string
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error { // ignore: the callback skips what it cannot read
		if err != nil {
			return nil // ignore: an unreadable subfolder is tried again next time
		}
		if d.IsDir() {
			if p != dir && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !job.Takes(p) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil // ignore: gone in the meantime
		}
		present[p] = true
		s, ok := w.seen[p]
		if !ok || s.size != info.Size() || !s.mod.Equal(info.ModTime()) {
			w.seen[p] = watchSeen{size: info.Size(), mod: info.ModTime(), at: now}
			return nil
		}
		if now.Sub(s.at) >= watchQuiet && now.Sub(info.ModTime()) >= watchQuiet && !w.q.known(p) && !job.HasResults(p, outDir) {
			ready = append(ready, p)
		}
		return nil
	})
	for p := range w.seen {
		if !present[p] {
			delete(w.seen, p)
		}
	}
	if len(ready) > 0 {
		w.q.add(ready, jobOptions{}, true)
	}
}

// watchFolderProblem says what is wrong with a watched folder, "" when it
// can be used.
func watchFolderProblem(dir string) string {
	if dir == "" {
		return ""
	}
	fi, err := os.Stat(dir)
	if err != nil {
		return "The watched folder is not there"
	}
	if !fi.IsDir() {
		return "The watched folder is a file, not a folder"
	}
	return ""
}
