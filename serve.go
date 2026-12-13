// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package main

// The local web page (command serve, and the start without files). It
// listens on 127.0.0.1 only: on a server it is used through remote desktop
// or an SSH tunnel, never over the network (webguard.go). The page asks
// for the state every second; there is no push channel to keep alive.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/burnersen/SuperSubtitler-v2/internal/job"
	"github.com/burnersen/SuperSubtitler-v2/internal/lang"
	"github.com/burnersen/SuperSubtitler-v2/internal/media"
	"github.com/burnersen/SuperSubtitler-v2/internal/runtime"
	"github.com/burnersen/SuperSubtitler-v2/internal/subtitle"
	"github.com/burnersen/SuperSubtitler-v2/internal/web"
)

type webServer struct {
	paths  appPaths
	logger *slog.Logger
	q      *queue
	quit   context.CancelFunc
	key    string // of the page, handed to the version after an update
	upd    updater

	mu        sync.Mutex
	cfg       config
	rt        *runtime.Runtime
	cleaner   subtitle.Cleaner
	dl        downloadState
	setup     setupState
	setupStop context.CancelFunc
	port      int           // where the page listens, for the link
	look      analysisState // the tracks being listened to for the choice
}

// analysisState: how far "Choose audio tracks" is.
type analysisState struct {
	Running bool   `json:"running"`
	Track   int    `json:"track"`
	Tracks  int    `json:"tracks"`
	Stage   string `json:"stage"`
}

// downloadState is the download that runs right now, for the page.
type downloadState struct {
	What  string `json:"what"`
	Done  int64  `json:"done"`
	Total int64  `json:"total"`
}

// setupState is the "download everything now" of the page.
type setupState struct {
	Running bool      `json:"running"`
	Error   *apiError `json:"error,omitempty"`
}

func serve(ctx context.Context, cfg config, paths appPaths, out *output, logger *slog.Logger, open bool) error {
	if afterUpdate > 0 {
		// The version before ends a moment after it started this one.
		if err := waitForExit(afterUpdate, 30*time.Second); err != nil {
			logger.Warn("the version before does not end", "pid", afterUpdate, "err", err)
		}
	}
	handedKey := os.Getenv(keyEnv)
	_ = os.Unsetenv(keyEnv) // ignore: only for this start, never for programs it starts
	if url, ok := runningPage(paths); ok {
		if key, replaced := replaceOlder(url, logger); replaced {
			out.Info("An older version was running; it was ended, this one takes over.")
			if handedKey == "" {
				handedKey = key // the open browser tab keeps working
			}
		} else {
			out.OK("SuperSubtitler-v2 runs already: " + url)
			if open && hasDesktop() {
				if err := openURL(url); err != nil {
					out.Warn("Cannot open the browser (" + err.Error() + "). Open the address above yourself.")
				}
			}
			return nil
		}
	}
	_ = os.RemoveAll(paths.WorkDir()) // ignore: leftovers of an earlier run; recreated per job
	refreshInstall(logger)

	guard, err := newWebGuardKey("ssv2", cfg.Port, handedKey)
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", guardListenAddr(cfg.Port))
	if err != nil {
		if errors.Is(err, syscall.EADDRINUSE) || strings.Contains(err.Error(), "address already in use") || strings.Contains(err.Error(), "Only one usage") {
			return userError(err, fmt.Sprintf("Port %d is used by another program", cfg.Port),
				"Choose another port with port= in "+paths.ConfigFile+" (for example 47831).")
		}
		return userError(err, "Cannot start the web page", "The log file has the details.")
	}

	ctx, quit := context.WithCancel(ctx)
	defer quit()
	s := &webServer{paths: paths, logger: logger, quit: quit, cfg: cfg, key: guard.key, port: cfg.Port}
	s.cleaner = loadCleaner(paths, out, logger)
	if s.rt, err = newRuntime(cfg, paths, s.progress); err != nil {
		return err
	}
	s.q = newQueue(s.runJob)
	s.q.keep(paths.QueueFile(), logger)
	s.cleanDrops()
	go s.q.work(ctx)
	go newWatcher(s.watchFolder, s.q).run(ctx)

	srv := &http.Server{
		Handler:           guard.wrap(s.routes()),
		ReadHeaderTimeout: 10 * time.Second,
	}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()

	url := guard.url()
	if err := writeFileAtomic(paths.ServeFile(), []byte(url+"\n"), 0o600); err != nil {
		logger.Warn("cannot write serve.txt", "err", err)
	}
	defer func() {
		if data, err := os.ReadFile(paths.ServeFile()); err == nil && strings.TrimSpace(string(data)) == url {
			_ = os.Remove(paths.ServeFile()) // ignore: a second start checks the page anyway
		}
	}()

	logger.Info("web page started", "addr", guardListenAddr(cfg.Port))
	out.OK("The web page runs: " + url)
	if !hasDesktop() {
		out.Info(fmt.Sprintf("No desktop here (SSH?). From your own computer: ssh -L %d:127.0.0.1:%d <server>, then open the address above there.", cfg.Port, cfg.Port))
	} else if open && afterUpdate == 0 {
		if err := openURL(url); err != nil {
			out.Warn("Cannot open the browser (" + err.Error() + "). Open the address above yourself.")
		}
	}
	out.Info("Ctrl+C or Quit on the page ends the program.")

	select {
	case <-ctx.Done():
	case err := <-done:
		if !errors.Is(err, http.ErrServerClosed) {
			return userError(err, "The web page stopped", "Start the program again; the log file has the details.")
		}
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdown) // ignore: the program ends anyway
	logger.Info("web page stopped")
	return nil
}

// showLink prints the address of the running page with its key, for
// another browser or another user account on this computer.
func showLink(out *output, paths appPaths) error {
	url, ok := runningPage(paths)
	if !ok {
		return userError(nil, "SuperSubtitler-v2 is not running", "Start it (start menu, or supersubtitler-v2 serve); it shows the link then.")
	}
	out.OK("Open this address in any browser on this computer: " + url)
	return nil
}

// runningPage reads serve.txt and checks that the page there answers, so a
// second start opens the first one instead of failing on the port.
func runningPage(paths appPaths) (string, bool) {
	data, err := os.ReadFile(paths.ServeFile())
	if err != nil {
		return "", false
	}
	url := strings.TrimSpace(string(data))
	if !strings.HasPrefix(url, "http://127.0.0.1:") {
		return "", false
	}
	client := &http.Client{Timeout: 2 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Get(url)
	if err != nil {
		return "", false
	}
	resp.Body.Close()
	return url, resp.StatusCode == http.StatusSeeOther || resp.StatusCode == http.StatusOK
}

// replaceOlder ends a running copy of another version, so a new install
// is used at the next start and not the copy still running. A copy that
// works on videos is left alone (it would lose its work). It gives back
// the key of the ended copy.
func replaceOlder(url string, logger *slog.Logger) (string, bool) {
	base, query, _ := strings.Cut(url, "?")
	key := strings.TrimPrefix(query, "t=")
	client := &http.Client{Timeout: 3 * time.Second}
	var info struct {
		Version string `json:"version"`
	}
	var state struct {
		Jobs []struct {
			State string `json:"state"`
		} `json:"jobs"`
	}
	if getJSON(client, base+"api/info?t="+key, &info) != nil || info.Version == version {
		return "", false
	}
	if getJSON(client, base+"api/state?t="+key, &state) != nil {
		return "", false
	}
	for _, j := range state.Jobs {
		if j.State == "running" || j.State == "waiting" {
			logger.Info("an older version works on videos; it stays", "version", info.Version)
			return "", false
		}
	}
	resp, err := client.Post(base+"api/quit?t="+key, "application/json", strings.NewReader("{}"))
	if err != nil {
		return "", false
	}
	resp.Body.Close()
	logger.Info("ended the older version", "version", info.Version)
	for range 50 {
		time.Sleep(200 * time.Millisecond)
		c, err := net.DialTimeout("tcp", strings.TrimSuffix(strings.TrimPrefix(base, "http://"), "/"), 200*time.Millisecond)
		if err != nil {
			return key, true
		}
		c.Close()
	}
	return "", false
}

func getJSON(client *http.Client, url string, v any) error {
	resp, err := client.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s", resp.Status)
	}
	return json.NewDecoder(resp.Body).Decode(v)
}

func (s *webServer) progress(what string, done, total int64) {
	s.mu.Lock()
	s.dl = downloadState{What: what, Done: done, Total: total}
	s.mu.Unlock()
}

func (s *webServer) watchFolder() (string, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if watchFolderProblem(s.cfg.WatchFolder) != "" {
		return "", ""
	}
	return s.cfg.WatchFolder, s.cfg.OutputFolder
}

// runJob works on one file of the queue with the settings of this moment.
func (s *webServer) runJob(ctx context.Context, j *webJob, emit func(job.Event)) (*job.Result, error) {
	s.mu.Lock()
	cfg, rt, cleaner := s.cfg, s.rt, s.cleaner
	s.mu.Unlock()
	defer s.progress("", 0, 0)
	st := jobSettings(cfg, cleaner)
	if j.Opts.Model != "" {
		st.Model = j.Opts.Model
	}
	st.Language, st.Translate, st.Force = j.Opts.Lang, j.Opts.Translate, j.Opts.Force
	if j.Opts.To != nil {
		codes, err := parseLanguages(*j.Opts.To)
		if err != nil {
			return nil, userError(err, "Unknown language to translate into: "+*j.Opts.To, "Write codes like de or de,fr.")
		}
		st.TranslateTo = splitList(codes)
	}
	st.FromSubtitle = fromSubtitle(j.Opts.FromSub)
	if j.Opts.Music {
		st.ForMusic()
	}
	if j.Opts.Other != nil {
		st.Other = *j.Opts.Other
	}
	if j.Opts.Original != nil {
		st.Original = *j.Opts.Original
	}
	switch j.Opts.Format {
	case "mkv", "mp4":
		st.MP4, st.SRTOnly = j.Opts.Format == "mp4", false
	case "srt":
		st.SRTOnly = true
	}
	if j.Opts.Keep != nil {
		keep, err := parseKeepSubtitles(*j.Opts.Keep)
		if err != nil {
			return nil, userError(err, "Unknown choice of subtitle tracks: "+*j.Opts.Keep, "Write all, new, or languages like de,en.")
		}
		st.Keep = media.ParseKeep(keep)
	}
	for _, t := range j.Opts.Tracks {
		st.Tracks = append(st.Tracks, t-1)
	}
	dropped := s.inDrops(j.Path)
	if dropped {
		st.OutDir = dropResults(cfg.OutputFolder)
	}
	start := time.Now()
	res, err := newRunner(rt, cfg, s.paths, s.logger).Run(ctx, j.Path, st, emit)
	if err != nil {
		s.logger.Warn("file failed", "file", j.Path, "err", err)
	} else {
		s.logger.Info("file done", "file", j.Path, "seconds", int(time.Since(start).Seconds()), "subtitles", len(res.Subtitles))
		if dropped {
			// The copy has done its work; the results are in st.OutDir.
			if err := os.Remove(j.Path); err != nil {
				s.logger.Warn("dropped copy not deleted", "file", j.Path, "err", err)
			}
			os.Remove(filepath.Dir(j.Path)) // ignore: only an empty folder goes
		}
	}
	return res, err
}

func (s *webServer) routes() http.Handler {
	mux := http.NewServeMux()
	assets := web.Assets()
	mux.HandleFunc("GET /{$}", s.page)
	mux.Handle("GET /assets/", http.StripPrefix("/assets/", noCache(http.FileServerFS(assets))))
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, assets, "icon.svg")
	})
	mux.HandleFunc("GET /api/info", s.info)
	mux.HandleFunc("GET /api/state", s.state)
	mux.HandleFunc("GET /api/browse", s.browse)
	mux.HandleFunc("GET /api/settings", s.settings)
	mux.HandleFunc("/api/settings", requireJSON(s.saveSettings))
	mux.HandleFunc("/api/jobs", requireJSON(s.addJobs))
	mux.HandleFunc("/api/jobs/cancel", requireJSON(s.jobAction(s.q.cancelJob)))
	mux.HandleFunc("/api/jobs/retry", requireJSON(s.jobAction(s.q.retry)))
	mux.HandleFunc("/api/jobs/clear", requireJSON(func(w http.ResponseWriter, r *http.Request) {
		s.q.clear()
		s.cleanDrops()
		writeJSON(w, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("/api/upload", s.upload)
	mux.HandleFunc("/api/analyse", requireJSON(s.analyse))
	mux.HandleFunc("GET /api/subtitles", s.subtitles)
	mux.HandleFunc("GET /api/analyse/state", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		st := s.look
		s.mu.Unlock()
		writeJSON(w, st)
	})
	mux.HandleFunc("/api/setup/cancel", requireJSON(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		if s.setupStop != nil {
			s.setupStop()
		}
		s.mu.Unlock()
		writeJSON(w, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("GET /api/link", func(w http.ResponseWriter, r *http.Request) {
		// The page has the key in its cookie already; this gives it as a
		// link to paste into another browser.
		writeJSON(w, map[string]string{"url": fmt.Sprintf("http://127.0.0.1:%d/?t=%s", s.port, s.key)})
	})
	mux.HandleFunc("GET /api/update", s.updateCheck)
	mux.HandleFunc("GET /api/update/state", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"version": version, "state": s.upd.get()})
	})
	mux.HandleFunc("/api/update/install", requireJSON(s.updateInstall))
	mux.HandleFunc("/api/setup", requireJSON(s.startSetup))
	mux.HandleFunc("/api/show", requireJSON(s.show))
	mux.HandleFunc("/api/pick", requireJSON(s.pick))
	mux.HandleFunc("GET /api/words", s.words)
	mux.HandleFunc("GET /api/report", s.report)
	mux.HandleFunc("/api/words", requireJSON(s.saveWords))
	mux.HandleFunc("/api/words/read", requireJSON(s.readWords))
	mux.HandleFunc("/api/quit", requireJSON(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]bool{"ok": true})
		// Ended on purpose: the console window closes at once, it does not
		// wait for Enter (main) like after an error.
		quitByPage.Store(true)
		go func() { time.Sleep(300 * time.Millisecond); s.quit() }()
	}))
	return securityHeaders(mux)
}

// securityHeaders: nothing from other places, nothing inline (kit 13, G8).
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self'; script-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

// noCache: a new version of the program brings new files at the same path.
func noCache(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		next.ServeHTTP(w, r)
	})
}

// page is index.html with language and theme filled in, so the first
// paint is right.
func (s *webServer) page(w http.ResponseWriter, r *http.Request) {
	data, err := fs.ReadFile(web.Assets(), "index.html")
	if err != nil {
		http.Error(w, "index.html is missing", http.StatusInternalServerError)
		return
	}
	s.mu.Lock()
	ui := s.cfg.UILanguage
	s.mu.Unlock()
	l := pageLanguage(r, ui)
	head := `<html lang="` + l + `"`
	if c, err := r.Cookie("ssv2_theme"); err == nil && (c.Value == "light" || c.Value == "dark" || c.Value == "black") {
		head += ` data-theme="` + c.Value + `"`
	}
	data = bytes.Replace(data, []byte(`<html lang="en"`), []byte(head), 1)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(data) // ignore: the browser went away
}

// pageLanguage: the cookie of the language switch, else the setting, else
// what the browser asks for.
func pageLanguage(r *http.Request, setting string) string {
	if c, err := r.Cookie("ssv2_lang"); err == nil && (c.Value == "en" || c.Value == "de") {
		return c.Value
	}
	if setting == "en" || setting == "de" {
		return setting
	}
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(r.Header.Get("Accept-Language"))), "de") {
		return "de"
	}
	return "en"
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(v) // ignore: the browser went away
}

func writeError(w http.ResponseWriter, status int, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": toAPIError(err)}) // ignore: the browser went away
}

func readJSON(r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	if err := dec.Decode(v); err != nil {
		return userError(err, "The page sent something the program does not understand", "Load the page again.")
	}
	return nil
}

type modelInfo struct {
	Key       string `json:"key"`
	Name      string `json:"name"`
	Size      int64  `json:"size"`
	Translate bool   `json:"translate"`
}

type langInfo struct {
	Code string `json:"code"`
	EN   string `json:"en"`
	DE   string `json:"de"`
}

// info is what does not change while the program runs.
func (s *webServer) info(w http.ResponseWriter, r *http.Request) {
	m := s.rt.Manifest()
	var models []modelInfo
	for _, k := range m.ModelKeys() {
		md := m.Models[k]
		models = append(models, modelInfo{Key: k, Name: md.Name, Size: md.Size, Translate: md.Translate})
	}
	var langs []langInfo
	for _, l := range lang.All() {
		langs = append(langs, langInfo{Code: l.Code, EN: lang.Name(l.Code, false), DE: lang.Name(l.Code, true)})
	}
	writeJSON(w, map[string]any{
		"version": version, "platform": runtime.Platform(), "models": models, "languages": langs,
		"engine": m.Engine.Version, "ffmpeg": m.FFmpeg.Version,
		"configFile": s.paths.ConfigFile, "cleanerFile": s.paths.CleanerFile(), "logFile": s.paths.LogFile,
		"picker": hasPicker(), "extensions": slices.Concat(job.VideoExt, job.AudioExt),
	})
}

// state is what the page shows and asks for every second.
func (s *webServer) state(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	cfg, dl, setup := s.cfg, s.dl, s.setup
	s.mu.Unlock()
	names, bytes := s.rt.Missing(cfg.Model)
	if cfg.TranslateTo != "" {
		n, b := s.rt.MissingTranslator()
		names, bytes = append(names, n...), bytes+b
	}
	if names == nil {
		names = []string{}
	}
	writeJSON(w, map[string]any{
		"jobs":          s.q.list(),
		"download":      dl,
		"setup":         setup,
		"missing":       map[string]any{"names": names, "bytes": bytes},
		"watch":         map[string]any{"folder": cfg.WatchFolder, "problem": watchFolderProblem(cfg.WatchFolder)},
		"model":         cfg.Model,
		"translateTo":   cfg.TranslateTo,
		"keepSubtitles": cfg.KeepSubtitles,
		"format":        map[bool]string{true: "srt", false: cfg.Container}[cfg.SRTOnly],
		"other":         cfg.OtherLanguages,
		"original":      cfg.OriginalTrack,
		"outputs":       map[string]any{"container": cfg.Container, "srtOnly": cfg.SRTOnly, "folder": cfg.OutputFolder},
	})
}

func (s *webServer) browse(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	outDir := s.cfg.OutputFolder
	s.mu.Unlock()
	l, err := browse(r.URL.Query().Get("path"), outDir)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, l)
}

type settingInfo struct {
	Key     string   `json:"key"`
	Label   string   `json:"label"`
	Comment string   `json:"comment"`
	Group   string   `json:"group"`
	Value   string   `json:"value"`
	Default string   `json:"default"`
	Choices []string `json:"choices,omitempty"`
	Bool    bool     `json:"bool,omitempty"`
}

func (s *webServer) settings(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	cfg := s.cfg
	s.mu.Unlock()
	list := make([]settingInfo, 0, len(settings))
	for _, st := range settings {
		list = append(list, settingInfo{
			Key: st.key, Label: st.label, Comment: st.comment, Group: st.group,
			Value: settingValue(cfg, st.key), Default: st.def, Choices: st.choices,
			Bool: st.def == "true" || st.def == "false",
		})
	}
	writeJSON(w, map[string]any{"settings": list, "file": s.paths.ConfigFile})
}

func (s *webServer) saveSettings(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Values map[string]string `json:"values"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	cfg, err := saveSettings(s.paths.ConfigFile, req.Values)
	if err != nil {
		var ue *UserError
		if !errors.As(err, &ue) {
			err = userError(err, "Not saved: "+err.Error(), "Correct the value and save again.")
		}
		writeError(w, http.StatusBadRequest, err)
		return
	}
	rt, err := newRuntime(cfg, s.paths, s.progress)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	portChanged := cfg.Port != s.cfg.Port
	cfg.Port = s.cfg.Port // the running server keeps its port until the next start
	s.cfg, s.rt = cfg, rt
	s.cleaner = loadCleaner(s.paths, nil, s.logger)
	s.logger.Info("settings saved", "keys", len(req.Values))
	writeJSON(w, map[string]any{"ok": true, "restart": portChanged})
}

func (s *webServer) addJobs(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Paths []string   `json:"paths"`
		Opts  jobOptions `json:"opts"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if req.Opts.Lang != "" {
		if _, ok := lang.Find(req.Opts.Lang); !ok {
			writeError(w, http.StatusBadRequest, userError(nil, "Unknown language "+req.Opts.Lang, "Choose one from the list."))
			return
		}
	}
	files, problems := collectFiles(req.Paths)
	if len(files) == 0 {
		writeError(w, http.StatusBadRequest, userError(nil, "No video or audio file found in what was chosen",
			"Choose video files (mkv, mp4, avi ...) or folders that hold them."))
		return
	}
	n := s.q.add(files, req.Opts, false)
	writeJSON(w, map[string]any{"added": n, "problems": problems})
}

func (s *webServer) jobAction(do func(int) bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID int `json:"id"`
		}
		if err := readJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, map[string]bool{"ok": do(req.ID)})
	}
}

// analyse looks at the audio tracks of one file and which language each
// one speaks, for the choice of tracks.
func (s *webServer) analyse(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path  string `json:"path"`
		Model string `json:"model"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.mu.Lock()
	cfg, rt, cleaner := s.cfg, s.rt, s.cleaner
	s.mu.Unlock()
	st := jobSettings(cfg, cleaner)
	if req.Model != "" {
		st.Model = req.Model
	}
	s.mu.Lock()
	s.look = analysisState{Running: true, Stage: string(job.StagePrepare)}
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.look = analysisState{}
		s.mu.Unlock()
	}()
	// r.Context ends when the page stops waiting (Stop): the engine ends with it.
	plan, err := newRunner(rt, cfg, s.paths, s.logger).Analyse(r.Context(), req.Path, st, func(e job.Event) {
		s.mu.Lock()
		s.look = analysisState{Running: true, Track: e.Track, Tracks: e.Tracks, Stage: string(e.Stage)}
		s.mu.Unlock()
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, plan)
}

// startSetup downloads everything in the background (setup on the command line).
func (s *webServer) startSetup(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	if s.setup.Running {
		s.mu.Unlock()
		writeJSON(w, map[string]bool{"ok": true})
		return
	}
	s.setup = setupState{Running: true}
	cfg, rt := s.cfg, s.rt
	ctx, stop := context.WithCancel(context.Background())
	s.setupStop = stop
	s.mu.Unlock()
	go func() {
		defer stop()
		err := func() error {
			if _, _, err := rt.FFmpeg(ctx); err != nil {
				return err
			}
			if _, err := rt.Engine(ctx); err != nil {
				return err
			}
			for _, k := range []string{runtime.VADModel, cfg.Model} {
				if _, err := rt.ModelPath(ctx, k); err != nil {
					return err
				}
			}
			if cfg.TranslateTo != "" { // the page asks for it too ("Load now")
				if _, _, err := rt.Translator(ctx); err != nil {
					return err
				}
			}
			return nil
		}()
		s.mu.Lock()
		s.setup, s.setupStop = setupState{}, nil
		if ctx.Err() != nil {
			err = nil // stopped on the page: nothing to report
		}
		if err != nil {
			s.setup.Error = toAPIError(err)
			s.logger.Warn("setup failed", "err", err)
		}
		s.dl = downloadState{}
		s.mu.Unlock()
	}()
	writeJSON(w, map[string]bool{"ok": true})
}

// show opens the file manager at a result or a folder.
func (s *webServer) show(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if !filepath.IsAbs(req.Path) {
		writeError(w, http.StatusBadRequest, userError(nil, "Not a full path: "+req.Path, "Load the page again."))
		return
	}
	if _, err := os.Stat(req.Path); err != nil {
		writeError(w, http.StatusNotFound, userError(err, "Not there any more: "+req.Path, "It was moved or deleted."))
		return
	}
	if !hasDesktop() {
		writeError(w, http.StatusBadRequest, userError(nil, "There is no desktop to show the folder on", "The path is: "+req.Path))
		return
	}
	if err := showInFolder(req.Path); err != nil {
		writeError(w, http.StatusInternalServerError, userError(err, "Cannot open the file manager", "The path is: "+req.Path))
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

// subtitles lists what a video brings that can be translated: its subtitle
// tracks and .srt files next to it (film.srt, film.en.srt ...).
func (s *webServer) subtitles(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Query().Get("path")
	s.mu.Lock()
	rt := s.rt
	s.mu.Unlock()
	ff, fp, err := rt.FFmpeg(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	info, err := media.Probe(r.Context(), media.Tools{FFmpeg: ff, FFprobe: fp}, path)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	type srtFile struct {
		Path string `json:"path"`
		Name string `json:"name"`
		Lang string `json:"lang"`
	}
	files := []srtFile{}
	base := strings.TrimSuffix(path, filepath.Ext(path))
	if matches, err := filepath.Glob(globEscape(base) + "*.srt"); err == nil {
		for _, m := range matches {
			files = append(files, srtFile{Path: m, Name: filepath.Base(m), Lang: job.SRTLang(m)})
		}
	}
	tracks := info.Subtitles()
	if tracks == nil {
		tracks = []media.SubtitleTrack{}
	}
	// The audio tracks as the file names them, the best of every language
	// ticked; "Listen closely" (analyse) hears which language is spoken.
	var audio []media.Track
	for i, st := range info.Audio() {
		audio = append(audio, media.Track{Ordinal: i, Stream: st, Lang: st.Lang()})
	}
	best := media.BestPerLanguage(audio)
	sound := []job.TrackInfo{}
	for _, t := range audio {
		sound = append(sound, job.TrackInfo{Ordinal: t.Ordinal + 1, Label: t.Stream.Label(false), LabelDE: t.Stream.Label(true),
			Tag: t.Lang, Side: t.Stream.SideTrack(), Suggested: slices.Contains(best, t.Ordinal)})
	}
	writeJSON(w, map[string]any{"tracks": tracks, "files": files, "audio": sound, "video": info.HasVideo()})
}

// globEscape escapes the characters filepath.Glob would read as a pattern
// (not on Windows, where the backslash separates folders).
func globEscape(s string) string {
	if os.PathSeparator == '\\' {
		return s
	}
	return strings.NewReplacer("*", `\*`, "?", `\?`, "[", `\[`).Replace(s)
}
