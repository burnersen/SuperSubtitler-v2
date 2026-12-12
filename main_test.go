// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// runTool runs the program like a user would, with its files below a
// temporary folder, and returns exit code, stdout and stderr.
func runTool(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	t.Setenv(homeEnv, t.TempDir())
	t.Setenv("NO_COLOR", "1")
	var stdout, stderr bytes.Buffer
	code := run(args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestVersion(t *testing.T) {
	code, out, _ := runTool(t, "-version")
	if code != exitOK || !strings.Contains(out, "SuperSubtitler-v2 dev") {
		t.Fatalf("code %d, output %q", code, out)
	}
}

func TestNoArgumentsServesThePage(t *testing.T) {
	opts, err := parseFlags(nil, &bytes.Buffer{})
	if err != nil || opts.command != "serve" {
		t.Fatalf("command %q, err %v", opts.command, err)
	}
}

func TestUnknownFlagIsUsageError(t *testing.T) {
	if code, _, _ := runTool(t, "-nonsense"); code != exitUsage {
		t.Fatalf("code %d, want %d", code, exitUsage)
	}
}

func TestNoVideoGivenFails(t *testing.T) {
	file := filepath.Join(t.TempDir(), "a.txt")
	if err := os.WriteFile(file, []byte("abc"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := runTool(t, "-nowait", file)
	if code != exitError {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	for _, want := range []string{"Not a video or audio file, skipped", "No video or audio file found"} {
		if !strings.Contains(errOut, want) {
			t.Errorf("stderr lacks %q:\n%s", want, errOut)
		}
	}
	if !strings.Contains(out, "Settings file created") {
		t.Fatalf("first run should create the settings file: %q", out)
	}
}

// The spellings of the first SuperSubtitler keep working.
func TestColonFlags(t *testing.T) {
	opts, err := parseFlags([]string{"-lang:de", "-track:1,3", "-mp4", "-auto", `C:\films\a.mkv`}, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	if opts.lang != "de" || len(opts.tracks) != 2 || opts.tracks[0] != 0 || opts.tracks[1] != 2 || opts.container != "mp4" {
		t.Fatalf("%+v", opts)
	}
	if len(opts.files) != 1 || opts.files[0] != `C:\films\a.mkv` {
		t.Fatalf("files %q", opts.files)
	}
}

func TestBadTrackIsUsageError(t *testing.T) {
	if _, err := parseFlags([]string{"-track", "0", "a.mkv"}, &bytes.Buffer{}); err == nil {
		t.Fatal("track 0 accepted")
	}
}

func TestFinishMapsErrors(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	cases := []struct {
		name string
		err  error
		code int
		want string
	}{
		{"nil", nil, exitOK, ""},
		{"cancelled", context.Canceled, exitCancelled, "Stopped"},
		{"usage", usageError("no file given"), exitUsage, "no file given"},
		{"user", userError(errors.New("EACCES"), "Cannot read x", "Do y"), exitError, "Do y"},
		{"other", errors.New("boom"), exitError, "Details are in the log file"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := finish(newOutput(&stdout, &stderr), logger, "x.log", c.err)
			if code != c.code {
				t.Fatalf("code %d, want %d", code, c.code)
			}
			if !strings.Contains(stdout.String()+stderr.String(), c.want) {
				t.Fatalf("output lacks %q: %q %q", c.want, stdout.String(), stderr.String())
			}
		})
	}
}

// The technical cause must stay reachable for errors.Is, but must not be
// the headline the user reads.
func TestUserErrorKeepsCause(t *testing.T) {
	cause := os.ErrNotExist
	err := userError(cause, "Cannot open x", "Check the name")
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatal("cause lost")
	}
	var stdout, stderr bytes.Buffer
	finish(newOutput(&stdout, &stderr), slog.New(slog.DiscardHandler), "", err)
	if strings.Contains(stderr.String(), "file does not exist") {
		t.Fatalf("technical text shown as headline: %q", stderr.String())
	}
}

func TestCrashBecomesExitCode(t *testing.T) {
	var stdout, stderr bytes.Buffer
	out := newOutput(&stdout, &stderr)
	logger := slog.New(slog.DiscardHandler)
	code := func() (code int) {
		defer catchCrash(out, &logger, &code)
		panic("test")
	}()
	if code != exitError || !strings.Contains(stderr.String(), "internal error") {
		t.Fatalf("code %d, stderr %q", code, stderr.String())
	}
}

func TestToTakesLanguagesLikeTheFirstProgram(t *testing.T) {
	opts, err := parseFlags([]string{"-to:de,French", "a.mkv"}, &bytes.Buffer{})
	if err != nil || opts.to == nil || *opts.to != "de,fr" {
		t.Fatalf("to %v, err %v", opts.to, err)
	}
	opts, err = parseFlags([]string{"-to", "none", "a.mkv"}, &bytes.Buffer{})
	if err != nil || opts.to == nil || *opts.to != "" {
		t.Fatalf("none: to %v, err %v", opts.to, err)
	}
	opts, _ = parseFlags([]string{"a.mkv"}, &bytes.Buffer{})
	if opts.to != nil {
		t.Fatal("without -to the setting must count")
	}
	if _, err := parseFlags([]string{"-to:xx-nope", "a.mkv"}, &bytes.Buffer{}); err == nil {
		t.Fatal("a wrong language was taken")
	}
}
