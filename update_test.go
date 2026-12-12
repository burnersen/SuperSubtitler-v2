// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAnOlderReleaseIsNotInstalled(t *testing.T) {
	cases := []struct {
		running, latest, minimum string
		install                  bool
		says                     string
	}{
		{"1.2.0", "v1.3.0", "", true, "1.3.0 is available"},
		{"1.2.0", "v1.2.0", "", false, "newest version"},
		{"1.2.0", "v1.1.9", "", false, "newest version"},        // the latest release is older: no downgrade
		{"0.2.0", "v0.1.0", "0.2.0", false, "older than this"},  // older than this program needs
		{"1.2.0-rc1", "v1.2.0", "", true, "1.2.0 is available"}, // a release after its pre-release
		{"1.2.0", "v1.3.0-rc1", "", true, "available"},
		{"dev", "v1.3.0", "", false, "no version number"},
		{"1.2.0", "nightly", "", false, "no version number"},
	}
	for _, c := range cases {
		install, msg := updateDecision(c.running, c.latest, c.minimum)
		if install != c.install || !strings.Contains(msg, c.says) {
			t.Errorf("updateDecision(%s, %s, %q) = %v, %q", c.running, c.latest, c.minimum, install, msg)
		}
	}
}

func TestCompareVersions(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"1.2.3", "1.2.3", 0}, {"1.2.3", "1.2.4", -1}, {"1.10.0", "1.9.0", 1}, {"2.0.0", "1.99.99", 1},
		{"1.2.0-rc1", "1.2.0", -1}, {"1.2.0-rc2", "1.2.0-rc1", 1}, {"v1.2.3", "1.2.3", 0},
	} {
		if got, ok := compareVersions(c.a, c.b); !ok || got != c.want {
			t.Errorf("compareVersions(%s, %s) = %d, %v", c.a, c.b, got, ok)
		}
	}
	if _, ok := compareVersions("1.2", "1.2.0"); ok {
		t.Error("1.2 is no version of three numbers")
	}
}

func TestParseSums(t *testing.T) {
	a, b := strings.Repeat("a", 64), strings.Repeat("B", 64)
	sums := parseSums(a + "  Name.exe\n" + b + " *Name-arm64.exe\nnot a line\n\n")
	if sums["Name.exe"] != a || sums["Name-arm64.exe"] != strings.ToLower(b) || len(sums) != 2 {
		t.Fatalf("%v", sums)
	}
}

func TestLatestReleaseReadsTagAndAssets(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept") != "application/vnd.github+json" {
			http.Error(w, "wrong Accept", http.StatusBadRequest)
			return
		}
		fmt.Fprint(w, `{"tag_name":"v1.4.0","assets":[{"name":"Name.exe","browser_download_url":"https://example.org/Name.exe"},{"name":"SHA256SUMS.txt","browser_download_url":"https://example.org/SHA256SUMS.txt"}]}`)
	}))
	defer srv.Close()
	rel, err := latestRelease(context.Background(), srv.Client(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if rel.Tag != "v1.4.0" || rel.Assets["SHA256SUMS.txt"] != "https://example.org/SHA256SUMS.txt" {
		t.Fatalf("%+v", rel)
	}
	srv404 := httptest.NewServer(http.NotFoundHandler())
	defer srv404.Close()
	if _, err := latestRelease(context.Background(), srv404.Client(), srv404.URL); err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("want 404 in the error, got %v", err)
	}
}

func TestSwapKeepsTheOldFileAndCanBeUndone(t *testing.T) {
	dir := t.TempDir()
	current, fresh := filepath.Join(dir, "Name.exe"), filepath.Join(dir, "Name.exe.part")
	writeText(t, current, "old")
	writeText(t, fresh, "new")
	if err := swapInNew(current, fresh); err != nil {
		t.Fatal(err)
	}
	if readText(t, current) != "new" || readText(t, current+".bak") != "old" {
		t.Fatal("after the swap the new file must be in place and the old one the backup")
	}
	if err := restoreBackup(current); err != nil {
		t.Fatal(err)
	}
	if readText(t, current) != "old" || readText(t, current+".bak") != "new" {
		t.Fatal("restoreBackup must swap both, so it can be undone")
	}
}

func TestSwapPutsTheOldFileBackWhenTheNewOneIsMissing(t *testing.T) {
	dir := t.TempDir()
	current := filepath.Join(dir, "Name.exe")
	writeText(t, current, "old")
	if err := swapInNew(current, filepath.Join(dir, "missing.part")); err == nil {
		t.Fatal("want an error")
	}
	if readText(t, current) != "old" {
		t.Fatal("the old file must be back in place")
	}
}

func TestFileSHA256(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x")
	writeText(t, path, "abc")
	if got, err := fileSHA256(path); err != nil || got != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Fatalf("%s %v", got, err)
	}
}

func TestAfterUpdatePID(t *testing.T) {
	if pid, ok := afterUpdatePID([]string{"-x", "--after-update=4321"}); !ok || pid != 4321 {
		t.Fatal(pid, ok)
	}
	for _, args := range [][]string{nil, {"--after-update="}, {"--after-update=abc"}, {"--after-update=-5"}} {
		if _, ok := afterUpdatePID(args); ok {
			t.Errorf("%q must not count", args)
		}
	}
}

func TestWaitForExit(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	if err := waitForExit(cmd.ProcessState.Pid(), time.Second); err != nil {
		t.Fatalf("an ended process: %v", err)
	}
	if err := waitForExit(os.Getpid(), 200*time.Millisecond); err == nil {
		t.Fatal("this process still runs: want an error after the timeout")
	}
}

// The new file in TestCheckStarts is this test program, started with
// KIT_UPDATE_HELPER=<version>; it prints the version like -version would.
func TestUpdateHelper(t *testing.T) {
	v := os.Getenv("KIT_UPDATE_HELPER")
	if v == "" {
		t.Skip("only runs as the child of TestCheckStarts")
	}
	fmt.Println("SuperSubtitler-v2 " + v)
	os.Exit(0)
}

func TestCheckStarts(t *testing.T) {
	old := checkStartsArgs
	checkStartsArgs = []string{"-test.run=^TestUpdateHelper$"}
	defer func() { checkStartsArgs = old }()
	t.Setenv("KIT_UPDATE_HELPER", "1.4.0")
	if err := checkStarts(context.Background(), os.Args[0], "1.4.0"); err != nil {
		t.Fatal(err)
	}
	if err := checkStarts(context.Background(), os.Args[0], "1.5.0"); err == nil {
		t.Fatal("a file that names another version must fail")
	}
	if err := checkStarts(context.Background(), filepath.Join(t.TempDir(), "missing.exe"), "1.4.0"); err == nil {
		t.Fatal("a file that does not start must fail")
	}
}

func writeText(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readText(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
