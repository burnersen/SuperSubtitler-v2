// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package main

// The word list of the subtitle cleaner on the web page: shown and saved
// as two lists of terms, the file (cleaner.txt) stays the one place.

import (
	"errors"
	"io/fs"
	"net/http"
	"os"

	"github.com/burnersen/SuperSubtitler-v2/internal/subtitle"
)

type wordLists struct {
	Anywhere []string `json:"anywhere"`
	Whole    []string `json:"whole"`
}

func (s *webServer) words(w http.ResponseWriter, r *http.Request) {
	p := s.paths.CleanerFile()
	data, err := os.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		data, err = []byte(subtitle.DefaultCleanerFile), nil
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, userError(err, "Cannot read "+p, "Check that the program may read this file."))
		return
	}
	var now, def wordLists
	now.Anywhere, now.Whole = subtitle.Terms(string(data))
	def.Anywhere, def.Whole = subtitle.Terms(subtitle.DefaultCleanerFile)
	writeJSON(w, map[string]any{"words": now, "standard": def, "file": p})
}

func (s *webServer) saveWords(w http.ResponseWriter, r *http.Request) {
	var req wordLists
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.paths.CleanerFile()
	if err := writeFileAtomic(p, []byte(subtitle.CleanerFile(req.Anywhere, req.Whole)), 0o644); err != nil {
		writeError(w, http.StatusInternalServerError, userError(err, "Cannot save "+p, "Check that the program may write into this folder."))
		return
	}
	s.cleaner = loadCleaner(s.paths, nil, s.logger)
	s.logger.Info("word list saved", "anywhere", len(req.Anywhere), "whole", len(req.Whole))
	writeJSON(w, map[string]any{"ok": true})
}

// readWords reads a word list the user chose (one of SuperSubtitler 1
// too); the page adds its terms to the ones it shows.
func (s *webServer) readWords(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Text string `json:"text"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out wordLists
	out.Anywhere, out.Whole = subtitle.Terms(req.Text)
	writeJSON(w, out)
}
