// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"encoding/base64"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"unicode/utf16"
)

// The file window of Windows, shown by PowerShell (part of every Windows
// since 7): no extra file, no cgo. The start folder and the filter come in
// through the environment, so no path is ever pasted into the script.
const pickScript = `Add-Type -AssemblyName System.Windows.Forms
[Console]::OutputEncoding = [Text.Encoding]::UTF8
$owner = New-Object System.Windows.Forms.Form -Property @{ TopMost = $true; ShowInTaskbar = $false }
if ($env:SSV2_PICK_FOLDER -eq '1') {
  $d = New-Object System.Windows.Forms.FolderBrowserDialog
  $d.Description = $env:SSV2_PICK_TITLE
  $d.ShowNewFolderButton = $false
  if ($env:SSV2_PICK_DIR) { $d.SelectedPath = $env:SSV2_PICK_DIR }
  if ($d.ShowDialog($owner) -eq 'OK') { $d.SelectedPath }
} else {
  $d = New-Object System.Windows.Forms.OpenFileDialog
  $d.Title = $env:SSV2_PICK_TITLE
  $d.Multiselect = $true
  $d.Filter = $env:SSV2_PICK_FILTER
  if ($env:SSV2_PICK_DIR) { $d.InitialDirectory = $env:SSV2_PICK_DIR }
  if ($d.ShowDialog($owner) -eq 'OK') { $d.FileNames }
}`

// hasPicker: Windows always has its file window.
func hasPicker() bool { return true }

// pickFiles shows the file window of the system and returns the chosen
// files (or the folder); none when the user closed it.
func pickFiles(ctx context.Context, folder bool, dir, title string, exts []string) ([]string, error) {
	enc := utf16.Encode([]rune(pickScript))
	b := make([]byte, 2*len(enc))
	for i, c := range enc {
		b[2*i], b[2*i+1] = byte(c), byte(c>>8)
	}
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-STA", "-ExecutionPolicy", "Bypass",
		"-EncodedCommand", base64.StdEncoding.EncodeToString(b))
	pattern := "*" + strings.Join(exts, ";*")
	flag := "0"
	if folder {
		flag = "1"
	}
	cmd.Env = append(os.Environ(), "SSV2_PICK_FOLDER="+flag, "SSV2_PICK_DIR="+dir, "SSV2_PICK_TITLE="+title,
		"SSV2_PICK_FILTER="+pickFilterName+"|"+pattern+"|*.*|*.*")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	return pickLines(string(out)), nil
}
