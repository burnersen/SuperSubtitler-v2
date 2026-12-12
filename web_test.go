// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/burnersen/SuperSubtitler-v2/internal/job"
	"github.com/burnersen/SuperSubtitler-v2/internal/web"
)

// germanTable reads the German texts of i18n.js.
func germanTable(t *testing.T) map[string]bool {
	t.Helper()
	data, err := fs.ReadFile(web.Assets(), "i18n.js")
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	start, end := strings.Index(s, "/* german begin */"), strings.Index(s, "/* german end */")
	if start < 0 || end < start {
		t.Fatal("i18n.js: german markers missing")
	}
	de := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?m)^\s*"((?:[^"\\]|\\.)*)":`).FindAllStringSubmatch(s[start:end], -1) {
		de[strings.ReplaceAll(m[1], `\"`, `"`)] = true
	}
	return de
}

func TestEveryTextIsTranslated(t *testing.T) {
	de := germanTable(t)
	var texts []string
	call := regexp.MustCompile(`\bT\("((?:[^"\\]|\\.)*)"`)
	entries, err := fs.ReadDir(web.Assets(), ".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		data, err := fs.ReadFile(web.Assets(), e.Name())
		if err != nil {
			t.Fatal(err)
		}
		s := string(data)
		switch {
		case strings.HasSuffix(e.Name(), ".js"):
			for _, m := range call.FindAllStringSubmatch(s, -1) {
				texts = append(texts, m[1])
			}
		case strings.HasSuffix(e.Name(), ".html"):
			for _, m := range regexp.MustCompile(`data-t>([^<]+)<`).FindAllStringSubmatch(s, -1) {
				texts = append(texts, strings.TrimSpace(m[1]))
			}
			for _, m := range regexp.MustCompile(`data-t-title="([^"]+)"`).FindAllStringSubmatch(s, -1) {
				texts = append(texts, m[1])
			}
		}
	}
	for _, st := range settings {
		texts = append(texts, st.label, st.comment)
	}
	for _, text := range texts {
		if !de[text] {
			t.Errorf("no German text for %q", text)
		}
	}
}

func TestNoInlineScriptOrStyle(t *testing.T) {
	data, err := fs.ReadFile(web.Assets(), "index.html")
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	if regexp.MustCompile(`<script>|<style|style="|\son[a-z]+="`).MatchString(s) {
		t.Fatal("index.html has inline script or style (kit 13, G8)")
	}
	if !strings.Contains(s, `<html lang="en"`) {
		t.Fatal(`page() fills in <html lang="en"; the tag changed`)
	}
}

func TestSettingValueGivesTheDefaults(t *testing.T) {
	c := defaultConfig()
	for _, s := range settings {
		if got := settingValue(c, s.key); got != s.def {
			t.Errorf("%s: %q, want %q", s.key, got, s.def)
		}
		if s.label == "" {
			t.Errorf("%s has no label", s.key)
		}
	}
}

func TestSaveSettingsChangesOnlyItsLines(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.ini")
	if _, err := loadConfig(path); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(path)
	c, err := saveSettings(path, map[string]string{"model": "best", "maxLines": "3"})
	if err != nil {
		t.Fatal(err)
	}
	if c.Model != "best" || c.MaxLines != 3 {
		t.Fatalf("not applied: %+v", c)
	}
	after, _ := os.ReadFile(path)
	if len(strings.Split(string(before), "\n")) != len(strings.Split(string(after), "\n")) {
		t.Fatal("lines were added or removed")
	}
	if _, err := saveSettings(path, map[string]string{"maxLines": "9"}); err == nil {
		t.Fatal("a wrong value was saved")
	}
	if _, err := saveSettings(path, map[string]string{"prompt": "a\nb"}); err == nil {
		t.Fatal("a value with a line break was saved")
	}
}

func TestQueueRunsOneAfterTheOther(t *testing.T) {
	done := make(chan string, 3)
	q := newQueue(func(ctx context.Context, j *webJob, emit func(job.Event)) (*job.Result, error) {
		emit(job.Event{Stage: job.StageTranscribe, Percent: 50})
		done <- j.Path
		return &job.Result{Subtitles: []string{j.Path + ".en.srt"}}, nil
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go q.work(ctx)
	if n := q.add([]string{"/a.mkv", "/b.mkv", "/a.mkv"}, jobOptions{}, false); n != 2 {
		t.Fatalf("added %d, want 2 (no file twice)", n)
	}
	for _, want := range []string{"/a.mkv", "/b.mkv"} {
		select {
		case got := <-done:
			if got != want {
				t.Fatalf("got %s, want %s", got, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("queue does not run")
		}
	}
	deadline := time.Now().Add(5 * time.Second)
	for q.busy() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	for _, j := range q.list() {
		if j.State != jobDone || len(j.Subtitles) != 1 {
			t.Fatalf("job %s: %s", j.Path, j.State)
		}
	}
	q.clear()
	if len(q.list()) != 0 {
		t.Fatal("finished jobs stay after clear")
	}
}

func TestWatcherTakesOnlyFinishedCopies(t *testing.T) {
	dir := t.TempDir()
	video := filepath.Join(dir, "sub", "film.mkv")
	if err := os.MkdirAll(filepath.Dir(video), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(video, []byte("part"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(video, old, old); err != nil {
		t.Fatal(err)
	}
	q := newQueue(nil)
	now := time.Now()
	w := newWatcher(func() (string, string) { return dir, "" }, q)
	w.now = func() time.Time { return now }
	w.scan()
	if len(q.list()) != 0 {
		t.Fatal("taken at the first sight; the copy may still run")
	}
	now = now.Add(watchQuiet + time.Second)
	w.scan()
	if l := q.list(); len(l) != 1 || !l[0].Watched {
		t.Fatalf("not taken after it stayed the same: %+v", l)
	}
	if err := os.WriteFile(filepath.Join(dir, "sub", "film.en.srt"), []byte("1"), 0o644); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(dir, "film.subbed.mkv")
	if err := os.WriteFile(other, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	now = now.Add(2 * watchQuiet)
	w.scan()
	w.scan()
	if len(q.list()) != 1 {
		t.Fatal("a result of the program was taken as a new video")
	}
}

func TestBrowseShowsFoldersAndVideosOnly(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"a.mkv", "notes.txt", ".hidden.mkv", "b.mp3"} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "Folder"), 0o755); err != nil {
		t.Fatal(err)
	}
	l, err := browse(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Dirs) != 1 || len(l.Files) != 2 || l.Files[0].Name != "a.mkv" || l.Parent == "" {
		t.Fatalf("%+v", l)
	}
}

func TestBrowseShowsMadeVideosGreyedOut(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"Film.subbed.mp4", "Film.part.mkv", "Film.subbed.txt"} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	l, err := browse(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Files) != 1 || l.Files[0].Name != "Film.subbed.mp4" || !l.Files[0].Made || l.Files[0].Done {
		t.Fatalf("%+v", l.Files)
	}
	if got := walkMedia(dir); len(got) != 0 {
		t.Fatalf("a made video must never be worked on again: %+v", got)
	}
}

func TestWalkMediaFollowsLinkedFolders(t *testing.T) {
	base := t.TempDir()
	real := filepath.Join(base, "real", "Season 1")
	if err := os.MkdirAll(real, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(real, "E01.MKV"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(base, "Videos")
	if err := os.Symlink(filepath.Join(base, "real"), link); err != nil {
		t.Skip("no symlinks here:", err)
	}
	if err := os.Symlink(link, filepath.Join(real, "loop")); err != nil {
		t.Fatal(err)
	}
	got := walkMedia(link)
	if len(got) != 1 || filepath.Base(got[0].Path) != "E01.MKV" {
		t.Fatalf("%+v", got)
	}
}

func TestTypedPathsAreTidied(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip(err)
	}
	for in, want := range map[string]string{
		`"` + home + `"`: home,
		"  ~/Videos ":    filepath.Join(home, "Videos"),
		"~":              home,
		"/a/b/../c":      filepath.Clean("/a/c"),
	} {
		if got := cleanTypedPath(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestAnOlderRunningVersionIsReplaced(t *testing.T) {
	for _, tc := range []struct {
		name, version, jobs string
		want                bool
	}{
		{"older and idle", "0.0.1", `[]`, true},
		{"older but working", "0.0.1", `[{"state":"running"}]`, false},
		{"same version", version, `[]`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			quit := make(chan struct{}, 1)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Query().Get("t") != "k" {
					http.Error(w, "no", http.StatusForbidden)
					return
				}
				switch r.URL.Path {
				case "/api/info":
					_, _ = w.Write([]byte(`{"version":"` + tc.version + `"}`)) // ignore: test server
				case "/api/state":
					_, _ = w.Write([]byte(`{"jobs":` + tc.jobs + `}`)) // ignore: test server
				case "/api/quit":
					quit <- struct{}{}
				}
			}))
			go func() { <-quit; srv.Listener.Close() }()
			defer srv.Close()
			key, got := replaceOlder(srv.URL+"/?t=k", slog.New(slog.DiscardHandler))
			if got != tc.want || (got && key != "k") {
				t.Fatalf("replaced %v, key %q", got, key)
			}
		})
	}
}

func TestTheFileWindowGivesFullPathsOnly(t *testing.T) {
	got := pickLines("\ufeffC:\\Videos\\a.mkv\r\n\r\nrelative.mkv\n/home/b/c d.m4a\n")
	want := []string{"/home/b/c d.m4a"}
	if runtime.GOOS == "windows" {
		want = []string{"C:\\Videos\\a.mkv"} // a path without a drive is not a full one there
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}
