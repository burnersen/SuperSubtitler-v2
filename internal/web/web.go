// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

// Package web holds the files of the local web page, built into the
// program: HTML, style, scripts and icons. No file is loaded from the
// internet (kit 13, G8).
package web

import (
	"embed"
	"io/fs"
)

//go:embed assets
var files embed.FS

// Assets are the files below assets/, served at /assets/.
func Assets() fs.FS {
	sub, err := fs.Sub(files, "assets")
	if err != nil {
		panic(err) // the folder is built in; a test opens it
	}
	return sub
}
