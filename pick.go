// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package main

// "Choose files …" on the page opens the file window of the system on this
// computer (the page runs here, or over RDP on the server's desktop), with
// more than one file at a time. pick_windows.go and pick_other.go show it.

import (
	"errors"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/burnersen/SuperSubtitler-v2/internal/job"
)

var errNoPicker = errors.New("no file window on this computer")

const pickFilterName = "Videos and recordings"

// pickLines are the paths a file window printed, one per line.
func pickLines(out string) []string {
	var paths []string
	out = strings.TrimPrefix(out, "\ufeff") // PowerShell may start UTF-8 with its mark
	for _, l := range strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n") {
		if l = strings.TrimSpace(l); l != "" && filepath.IsAbs(l) {
			paths = append(paths, l)
		}
	}
	return paths
}

var picking sync.Mutex // one file window at a time

func (s *webServer) pick(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Folder bool   `json:"folder"`
		Dir    string `json:"dir"`
		Title  string `json:"title"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if !hasPicker() {
		writeError(w, http.StatusNotImplemented, userError(errNoPicker, "There is no file window on this computer", "Choose in the list of the page."))
		return
	}
	if !picking.TryLock() {
		writeError(w, http.StatusConflict, userError(nil, "A file window is open already", "It may be behind the browser."))
		return
	}
	defer picking.Unlock()
	if req.Dir != "" && !filepath.IsAbs(req.Dir) {
		req.Dir = ""
	}
	exts := slices.Concat(job.VideoExt, job.AudioExt)
	paths, err := pickFiles(r.Context(), req.Folder, req.Dir, req.Title, exts)
	if err != nil {
		s.logger.Warn("file window failed", "err", err)
		writeError(w, http.StatusInternalServerError, userError(err, "The file window did not open", "Choose in the list of the page."))
		return
	}
	if paths == nil {
		paths = []string{}
	}
	writeJSON(w, map[string]any{"paths": paths})
}
