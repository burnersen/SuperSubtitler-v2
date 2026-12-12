// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package main

// Building block "update on request" (kit 08-security.md S5, S13). Files:
// update.go, update_windows.go, update_other.go, update_test.go.
//
// Only on the button "Look for updates", never by itself:
//
//  1. latestRelease asks GitHub for the newest release.
//  2. updateDecision: no downgrade, nothing older than this program needs,
//     "you have the newest" as information.
//  3. The download goes through downloadVerified of the template go-cli
//     (.part, size, SHA-256); the checksum comes from SHA256SUMS.txt of the
//     same release (parseSums).
//  4. checkStarts runs the new file once with -version.
//  5. swapInNew: the running exe becomes <name>.bak (Windows allows renaming
//     a running exe, not overwriting it), the new file takes its name. If
//     that fails, the old file goes back at once. restoreBackup swaps back.
//  6. The new exe is started directly (never through cmd.exe, which opens a
//     console window) with --after-update=<pid>; afterUpdatePID and
//     waitForExit let it wait for the old process before it takes the
//     single instance lock. Only then the old one quits.
//
// Blocked while work runs: a restart would cut it off.
//
// Adapted from SuperSubtitler (gui/update.go, gui/core/version.go) and
// NVENCForgeGUI (rename instead of overwrite, wait for the old process).

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// afterUpdateFlag is passed to the new exe: --after-update=<pid of the old one>.
const afterUpdateFlag = "--after-update="

// githubRelease is the part of a GitHub release the update needs.
type githubRelease struct {
	Tag    string            // e.g. v1.2.3
	Assets map[string]string // file name -> download URL
}

// latestRelease asks GitHub for the newest published release (no drafts,
// no pre-releases). apiURL is https://api.github.com/repos/<owner>/<repo>/releases/latest.
// The client must have time limits (F9, newHTTPClient of the template).
func latestRelease(ctx context.Context, client *http.Client, apiURL string) (githubRelease, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return githubRelease{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := client.Do(req)
	if err != nil {
		return githubRelease{}, fmt.Errorf("ask GitHub for the newest release: %w", err)
	}
	defer resp.Body.Close() // ignore: read-only body
	if resp.StatusCode != http.StatusOK {
		return githubRelease{}, fmt.Errorf("ask GitHub for the newest release: %s", resp.Status)
	}
	var body struct {
		TagName string `json:"tag_name"`
		Assets  []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&body); err != nil {
		return githubRelease{}, fmt.Errorf("read the answer of GitHub: %w", err)
	}
	rel := githubRelease{Tag: body.TagName, Assets: map[string]string{}}
	for _, a := range body.Assets {
		rel.Assets[a.Name] = a.URL
	}
	return rel, nil
}

// updateDecision says whether the release with latestTag should replace the
// running version, and the sentence for the user. minimum is the oldest
// version this program can work with ("" = any).
func updateDecision(running, latestTag, minimum string) (install bool, message string) {
	latest := strings.TrimPrefix(latestTag, "v")
	if _, ok := parseVersion(running); !ok {
		return false, fmt.Sprintf("This build has no version number (%s), so it is not updated.", running)
	}
	if _, ok := parseVersion(latest); !ok {
		return false, fmt.Sprintf("The newest release has no version number (%q). Nothing was changed.", latestTag)
	}
	if minimum != "" {
		if c, _ := compareVersions(latest, minimum); c < 0 { // ignore: both checked above or by the caller
			return false, fmt.Sprintf("The newest release (%s) is older than this program needs (%s). Nothing was changed.", latest, minimum)
		}
	}
	if c, _ := compareVersions(latest, running); c <= 0 { // ignore: both checked above
		return false, fmt.Sprintf("You have the newest version (%s).", running)
	}
	return true, fmt.Sprintf("Version %s is available (you have %s).", latest, running)
}

type semver struct {
	nums [3]int
	pre  string // "" for a release; 1.2.0-rc1 comes before 1.2.0
}

func parseVersion(s string) (semver, bool) {
	var v semver
	core, pre, _ := strings.Cut(strings.TrimPrefix(s, "v"), "-")
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return v, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return v, false
		}
		v.nums[i] = n
	}
	v.pre = pre
	return v, true
}

// compareVersions is -1, 0 or 1 like strings.Compare; ok is false when one
// of them is no version. Pre-releases are compared as text (rc1 < rc2).
func compareVersions(a, b string) (int, bool) {
	va, okA := parseVersion(a)
	vb, okB := parseVersion(b)
	if !okA || !okB {
		return 0, false
	}
	for i := range va.nums {
		if va.nums[i] != vb.nums[i] {
			if va.nums[i] < vb.nums[i] {
				return -1, true
			}
			return 1, true
		}
	}
	switch {
	case va.pre == vb.pre:
		return 0, true
	case va.pre == "":
		return 1, true
	case vb.pre == "":
		return -1, true
	}
	return strings.Compare(va.pre, vb.pre), true
}

// parseSums reads SHA256SUMS.txt ("<hex>  <name>" or "<hex> *<name>").
func parseSums(text string) map[string]string {
	sums := map[string]string{}
	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		hash, name, ok := strings.Cut(strings.TrimSpace(sc.Text()), " ")
		if !ok || len(hash) != 64 {
			continue
		}
		if _, err := hex.DecodeString(hash); err != nil {
			continue
		}
		sums[strings.TrimPrefix(strings.TrimSpace(name), "*")] = strings.ToLower(hash)
	}
	return sums
}

// fileSHA256 is the checksum of a file as lower case hex.
func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close() // ignore: read-only
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", fmt.Errorf("read %s: %w", path, err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// checkStartsArgs are the arguments for the test start (a test changes them).
var checkStartsArgs = []string{"-version"}

// checkStarts runs the new file once with -version: it must start and name
// the version it claims to be.
func checkStarts(ctx context.Context, path, wantVersion string) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, checkStartsArgs...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("the new file does not start (%w): %s", err, strings.TrimSpace(string(out)))
	}
	if !strings.Contains(string(out), wantVersion) {
		return fmt.Errorf("the new file says %q, expected version %s", strings.TrimSpace(string(out)), wantVersion)
	}
	return nil
}

// swapInNew puts fresh in the place of current and keeps current as
// current.bak. If the second step fails, the old file goes back at once: a
// half done swap must never leave the user without a program.
func swapInNew(current, fresh string) error {
	bak := current + ".bak"
	if err := os.Remove(bak); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove the old backup %s: %w", bak, err)
	}
	if err := os.Rename(current, bak); err != nil {
		return fmt.Errorf("keep %s as a backup: %w", current, err)
	}
	if err := os.Rename(fresh, current); err != nil {
		if back := os.Rename(bak, current); back != nil {
			return fmt.Errorf("put the new file in place: %w; and putting the old one back failed too: %v (it is %s now)", err, back, bak)
		}
		return fmt.Errorf("put the new file in place (the old one is back): %w", err)
	}
	return nil
}

// restoreBackup swaps current and current.bak, so "bring back the old
// version" can be undone the same way.
func restoreBackup(current string) error {
	bak, tmp := current+".bak", current+".swap"
	if _, err := os.Stat(bak); err != nil {
		return fmt.Errorf("no backup to bring back: %w", err)
	}
	if err := os.Rename(current, tmp); err != nil {
		return fmt.Errorf("move %s aside: %w", current, err)
	}
	if err := os.Rename(bak, current); err != nil {
		if back := os.Rename(tmp, current); back != nil {
			return fmt.Errorf("bring back the backup: %w; and putting the current one back failed too: %v (it is %s now)", err, back, tmp)
		}
		return fmt.Errorf("bring back the backup: %w", err)
	}
	return os.Rename(tmp, bak)
}

// afterUpdatePID finds --after-update=<pid> in the arguments.
func afterUpdatePID(args []string) (int, bool) {
	for _, a := range args {
		if v, ok := strings.CutPrefix(a, afterUpdateFlag); ok {
			pid, err := strconv.Atoi(v)
			return pid, err == nil && pid > 0
		}
	}
	return 0, false
}
