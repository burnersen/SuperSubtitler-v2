// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package main

// The update of the web page (button "Update"), with the building block of
// update.go: look for the newest release, load the file for this computer,
// check it against SHA256SUMS.txt of the same release and with -version,
// swap it in (the old one stays as .bak), start it and end this one. The
// new program takes over the port and the key of the page, so the open
// browser tab goes on working after a reload.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

const releasesAPI = "https://api.github.com/repos/burnersen/SuperSubtitler-v2/releases/latest"

// keyEnv hands the key of the page to the program after an update.
const keyEnv = "SSV2_PAGE_KEY"

// releaseAsset is the file of the release for this computer.
func releaseAsset() string {
	switch runtime.GOOS + "-" + runtime.GOARCH {
	case "windows-amd64":
		return "SuperSubtitler-v2.exe"
	case "windows-arm64":
		return "SuperSubtitler-v2-arm64.exe"
	case "linux-amd64":
		return "supersubtitler-v2-linux-x86_64"
	case "linux-arm64":
		return "supersubtitler-v2-linux-aarch64"
	}
	return ""
}

func updateClient() *http.Client {
	return &http.Client{Timeout: 10 * time.Minute, Transport: &http.Transport{
		Proxy: http.ProxyFromEnvironment, ResponseHeaderTimeout: 30 * time.Second, TLSHandshakeTimeout: 20 * time.Second,
	}}
}

// updateState is what the page shows of an update.
type updateState struct {
	Running bool      `json:"running"`
	Step    string    `json:"step,omitempty"`
	Error   *apiError `json:"error,omitempty"`
}

type updater struct {
	mu    sync.Mutex
	state updateState
}

func (u *updater) set(s updateState) {
	u.mu.Lock()
	u.state = s
	u.mu.Unlock()
}

func (u *updater) get() updateState {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.state
}

// check asks GitHub for the newest release.
func (s *webServer) updateCheck(w http.ResponseWriter, r *http.Request) {
	rel, err := latestRelease(r.Context(), updateClient(), releasesAPI)
	if err != nil {
		writeError(w, http.StatusBadGateway, userError(err, "GitHub cannot be reached right now", "Try again in a moment."))
		return
	}
	install, msg := updateDecision(version, rel.Tag, "")
	if version == "dev" {
		install, msg = false, "This is a version built by hand; it is not updated."
	}
	writeJSON(w, map[string]any{
		"current": version, "latest": strings.TrimPrefix(rel.Tag, "v"), "install": install, "message": msg,
		"notes": "https://github.com/burnersen/SuperSubtitler-v2/releases/tag/" + rel.Tag,
		"state": s.upd.get(),
	})
}

// updateInstall starts the update in the background; the page follows it
// through updateCheck's state and then loads itself again.
func (s *webServer) updateInstall(w http.ResponseWriter, r *http.Request) {
	if s.q.busy() {
		writeError(w, http.StatusConflict, userError(nil, "Videos are being worked on", "Update when the queue is done, or stop it first."))
		return
	}
	if s.upd.get().Running {
		writeJSON(w, map[string]bool{"ok": true})
		return
	}
	s.upd.set(updateState{Running: true, Step: "Looking for the newest version"})
	go func() {
		err := s.runUpdate(context.Background())
		if err != nil {
			s.logger.Warn("update failed", "err", err)
			var ue *UserError
			if !errors.As(err, &ue) {
				err = userError(err, "The update did not work: "+err.Error(), "Your version stays as it is. Try again later.")
			}
			s.upd.set(updateState{Error: toAPIError(err)})
		}
	}()
	writeJSON(w, map[string]bool{"ok": true})
}

func (s *webServer) runUpdate(ctx context.Context) error {
	client := updateClient()
	rel, err := latestRelease(ctx, client, releasesAPI)
	if err != nil {
		return err
	}
	if install, msg := updateDecision(version, rel.Tag, ""); !install {
		return userError(nil, msg, "")
	}
	name := releaseAsset()
	fileURL, ok := rel.Assets[name]
	sumsURL, ok2 := rel.Assets["SHA256SUMS.txt"]
	if name == "" || !ok || !ok2 {
		return userError(nil, "The newest release has no file for this computer", "Download it from GitHub by hand.")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if e, err := filepath.EvalSymlinks(exe); err == nil {
		exe = e
	}
	sums, err := fetchText(ctx, client, sumsURL)
	if err != nil {
		return err
	}
	want := parseSums(sums)[name]
	if want == "" {
		return userError(nil, "The checksum of the new version is missing", "Nothing was changed.")
	}
	s.upd.set(updateState{Running: true, Step: "Downloading the new version"})
	fresh := exe + ".new"
	if err := fetchFile(ctx, client, fileURL, fresh); err != nil {
		return err
	}
	if got, err := fileSHA256(fresh); err != nil || got != want {
		_ = os.Remove(fresh) // ignore: a wrong download is no use
		return userError(err, "The downloaded file is not the one of the release (checksum)", "Nothing was changed. Try again later.")
	}
	s.upd.set(updateState{Running: true, Step: "Checking the new version"})
	if err := checkStarts(ctx, fresh, strings.TrimPrefix(rel.Tag, "v")); err != nil {
		_ = os.Remove(fresh) // ignore: see above
		return err
	}
	if err := swapInNew(exe, fresh); err != nil {
		return err
	}
	s.upd.set(updateState{Running: true, Step: "Starting the new version"})
	cmd := exec.Command(exe, "serve", "-nobrowser", afterUpdateFlag+strconv.Itoa(os.Getpid()))
	cmd.Env = append(os.Environ(), keyEnv+"="+s.key)
	detach(cmd)
	if err := cmd.Start(); err != nil {
		if back := restoreBackup(exe); back != nil {
			s.logger.Warn("putting the old version back failed", "err", back)
		}
		return fmt.Errorf("start the new version: %w", err)
	}
	_ = cmd.Process.Release() // ignore: it runs on its own
	s.logger.Info("updated, the new version takes over", "version", rel.Tag)
	time.Sleep(500 * time.Millisecond) // the page reads "Starting the new version" once more
	s.quit()
	return nil
}

func fetchText(ctx context.Context, client *http.Client, url string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s: %s", url, resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return string(b), err
}

func fetchFile(ctx context.Context, client *http.Client, url, path string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", url, resp.Status)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, resp.Body); err != nil {
		f.Close()
		_ = os.Remove(path) // ignore: a part of a file is no use
		return err
	}
	return f.Close()
}
