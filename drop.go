// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package main

// Videos and recordings dragged onto the page. The browser does not tell a
// page where a dropped file lies, so the page sends a copy (on this
// computer, nothing leaves it) into the drops folder. Its results go to the
// output folder of the settings, else Documents/SuperSubtitler-v2, and the
// copy is deleted once its subtitles are made.

import (
	"bufio"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/burnersen/SuperSubtitler-v2/internal/job"
)

var dropBatch = regexp.MustCompile(`^[a-z0-9]{1,32}$`)

// dropResults is where the results of dropped files go.
func dropResults(outputFolder string) string {
	if outputFolder != "" {
		return outputFolder
	}
	return filepath.Join(documentsDir(), "SuperSubtitler-v2")
}

// documentsDir is the user's Documents folder (Linux: as the desktop names
// it in user-dirs.dirs, "Dokumente" on a German one).
func documentsDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return os.TempDir()
	}
	if runtime.GOOS != "windows" {
		if f, err := os.Open(filepath.Join(home, ".config", "user-dirs.dirs")); err == nil {
			defer f.Close() // ignore: read only
			sc := bufio.NewScanner(f)
			for sc.Scan() {
				if v, ok := strings.CutPrefix(strings.TrimSpace(sc.Text()), "XDG_DOCUMENTS_DIR="); ok {
					v = strings.ReplaceAll(strings.Trim(v, `"`), "$HOME", home)
					if filepath.IsAbs(v) {
						return v
					}
				}
			}
		}
	}
	return filepath.Join(home, "Documents")
}

// inDrops tells whether path is a dropped copy.
func (s *webServer) inDrops(path string) bool {
	rel, err := filepath.Rel(s.paths.DropDir(), path)
	return err == nil && rel != "." && !strings.HasPrefix(rel, "..") && !filepath.IsAbs(rel)
}

// upload takes one dropped file: POST /api/upload?batch=abc&name=folder/film.mkv
// with the file as the body.
func (s *webServer) upload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || r.Header.Get("X-Ssv2-Drop") != "1" {
		http.Error(w, "Method not allowed.", http.StatusMethodNotAllowed)
		return
	}
	batch, name := r.URL.Query().Get("batch"), r.URL.Query().Get("name")
	rel := filepath.Clean(filepath.FromSlash(name))
	if !dropBatch.MatchString(batch) || name == "" || filepath.IsAbs(rel) || filepath.VolumeName(rel) != "" ||
		rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || !job.Takes(rel) {
		writeError(w, http.StatusBadRequest, userError(nil, "Not a video or recording: "+name, "Drop video or sound files, or folders that hold them."))
		return
	}
	dir := filepath.Join(s.paths.DropDir(), batch)
	dst := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		writeError(w, http.StatusInternalServerError, userError(err, "Cannot copy "+name, "Check the free space."))
		return
	}
	part := dst + ".part"
	f, err := os.Create(part)
	if err == nil {
		_, err = io.Copy(f, r.Body)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
	}
	if err == nil {
		err = os.Rename(part, dst)
	}
	if err != nil {
		os.Remove(part) // ignore: cleanup after an error
		writeError(w, http.StatusInternalServerError, userError(err, "Cannot copy "+name, "Check the free space."))
		return
	}
	s.mu.Lock()
	results := dropResults(s.cfg.OutputFolder)
	s.mu.Unlock()
	writeJSON(w, map[string]string{"path": dst, "dir": dir, "results": results})
}

// cleanDrops deletes dropped copies no job waits for any more, and empty
// folders.
func (s *webServer) cleanDrops() {
	need := map[string]bool{}
	for _, j := range s.q.list() {
		if j.State != jobDone && j.State != jobSkipped {
			need[j.Path] = true
		}
	}
	root := s.paths.DropDir()
	var dirs []string
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error { // ignore: a folder that cannot be read stays
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != root {
				dirs = append(dirs, p)
			}
			return nil
		}
		if !need[p] {
			if err := os.Remove(p); err != nil {
				s.logger.Warn("dropped copy not deleted", "file", p, "err", err)
			}
		}
		return nil
	})
	for i := len(dirs) - 1; i >= 0; i-- {
		os.Remove(dirs[i]) // ignore: only empty folders go
	}
}
