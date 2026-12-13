// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package main

// The error report: everything needed to find out why a video failed, as
// one text the user copies or saves with a click and sends on. It holds
// the version, the computer, the settings, the failed video and the end of
// the log file; no keys or passwords (the web page key is not in it).

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	goruntime "runtime"
	"strconv"
	"strings"
	"time"

	"github.com/burnersen/SuperSubtitler-v2/internal/runtime"
)

const reportLogBytes = 192 << 10 // the end of the log file: enough for the last few videos

func (s *webServer) report(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	cfg := s.cfg
	s.mu.Unlock()
	var b strings.Builder
	fmt.Fprintf(&b, "SuperSubtitler-v2 error report, %s\n", time.Now().Format("2006-01-02 15:04:05 -0700"))
	fmt.Fprintf(&b, "Version %s, %s, %d processor cores\n", version, runtime.Platform(), goruntime.NumCPU())
	m := s.rt.Manifest()
	fmt.Fprintf(&b, "Engine %s, FFmpeg %s\n", m.Engine.Version, m.FFmpeg.Version)

	if id, err := strconv.Atoi(r.URL.Query().Get("id")); err == nil {
		for _, j := range s.q.list() {
			if j.ID != id {
				continue
			}
			b.WriteString("\n== Video\n")
			fmt.Fprintf(&b, "%s\nState: %s, stage: %s\n", j.Path, j.State, j.Stage)
			if !j.Started.IsZero() {
				fmt.Fprintf(&b, "Started %s", j.Started.Format("15:04:05"))
				if !j.Ended.IsZero() {
					fmt.Fprintf(&b, ", ended %s (%s)", j.Ended.Format("15:04:05"), j.Ended.Sub(j.Started).Round(time.Second))
				}
				b.WriteString("\n")
			}
			if opts, err := json.Marshal(j.Opts); err == nil {
				fmt.Fprintf(&b, "Choices: %s\n", opts)
			}
			if j.Error != nil {
				fmt.Fprintf(&b, "Error: %s\nHint: %s\n", j.Error.Msg, j.Error.Hint)
			}
			for _, n := range j.Notes {
				fmt.Fprintf(&b, "Note: %s\n", n)
			}
		}
	}

	b.WriteString("\n== Settings\n")
	for _, st := range settings {
		fmt.Fprintf(&b, "%s=%s\n", st.key, settingValue(cfg, st.key))
	}

	b.WriteString("\n== End of the log file\n")
	b.WriteString(logTail(s.paths.LogFile, reportLogBytes))

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.WriteString(w, b.String()) // ignore: the browser went away
}

// logTail is the last n bytes of the log file, from a line start.
func logTail(path string, n int64) string {
	f, err := os.Open(path)
	if err != nil {
		return "(cannot read " + path + ": " + err.Error() + ")\n"
	}
	defer f.Close() // ignore: read only
	st, err := f.Stat()
	if err != nil {
		return "(cannot read " + path + ": " + err.Error() + ")\n"
	}
	from := max(0, st.Size()-n)
	data := make([]byte, st.Size()-from)
	if _, err := f.ReadAt(data, from); err != nil && err != io.EOF {
		return "(cannot read " + path + ": " + err.Error() + ")\n"
	}
	text := string(data)
	if from > 0 {
		if i := strings.IndexByte(text, '\n'); i >= 0 {
			text = text[i+1:]
		}
	}
	return text
}
