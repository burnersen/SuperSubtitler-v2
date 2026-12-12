// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

//go:build !windows

package main

import (
	"context"
	"errors"
	"os/exec"
	"strings"
)

// The file window of the Linux desktop: zenity (GNOME, Xfce, MATE, most
// xrdp desktops) or kdialog (KDE). Without either, or without a desktop,
// the page keeps its own folder list.
func pickTool() string {
	if !hasDesktop() {
		return ""
	}
	for _, t := range []string{"zenity", "kdialog"} {
		if _, err := exec.LookPath(t); err == nil {
			return t
		}
	}
	return ""
}

func hasPicker() bool { return pickTool() != "" }

// pickFiles shows the file window of the desktop and returns the chosen
// files (or the folder); none when the user closed it.
func pickFiles(ctx context.Context, folder bool, dir, title string, exts []string) ([]string, error) {
	tool := pickTool()
	if tool == "" {
		return nil, errNoPicker
	}
	// Linux file windows match names case by case: a camera's FILM.MP4 too.
	var both []string
	for _, e := range exts {
		both = append(both, e, strings.ToUpper(e))
	}
	exts = both
	if dir != "" && !strings.HasSuffix(dir, "/") {
		dir += "/"
	}
	var args []string
	switch {
	case tool == "zenity" && folder:
		args = []string{"--file-selection", "--directory", "--title=" + title, "--filename=" + dir}
	case tool == "zenity":
		args = []string{"--file-selection", "--multiple", "--separator=\n", "--title=" + title, "--filename=" + dir,
			"--file-filter=" + pickFilterName + " | *" + strings.Join(exts, " *"), "--file-filter=* | *"}
	case folder:
		args = []string{"--title", title, "--getexistingdirectory", dir}
	default:
		args = []string{"--title", title, "--getopenfilename", dir, "*" + strings.Join(exts, " *") + "|" + pickFilterName, "--multiple", "--separate-output"}
	}
	out, err := exec.CommandContext(ctx, tool, args...).Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return nil, nil // closed without a choice
	}
	if err != nil {
		return nil, err
	}
	return pickLines(string(out)), nil
}
