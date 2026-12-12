// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
)

// work is what the tool does: here, size and SHA-256 of every file. Replace
// it with the real work; keep the shape:
//
//   - a batch goes on when one file fails, and fails as a whole at the end
//   - every failure says what happened and what to do (UserError)
//   - Ctrl+C is checked between files and inside long loops
func work(ctx context.Context, cfg config, files []string, out *output, logger *slog.Logger) error {
	out.Step(fmt.Sprintf("Checking %d file(s)", len(files)))
	failed := 0
	for _, path := range files {
		if err := ctx.Err(); err != nil {
			return err
		}
		sum, size, err := hashFile(ctx, path, cfg.MaxFileSizeMB)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			failed++
			reportFileError(out, logger, err)
			continue
		}
		logger.Info("hashed", "file", path, "size", size)
		if cfg.ShowSize {
			out.OK(fmt.Sprintf("%s  %s  (%d bytes)", sum, path, size))
		} else {
			out.OK(fmt.Sprintf("%s  %s", sum, path))
		}
	}
	if failed > 0 {
		return userError(nil, fmt.Sprintf("%d of %d file(s) failed", failed, len(files)),
			"The messages above say what to do for each one.")
	}
	return nil
}

// reportFileError shows one failed file and carries on. Only for errors that
// do not end the batch; the batch result goes through finish.
func reportFileError(out *output, logger *slog.Logger, err error) {
	var ue *UserError
	if errors.As(err, &ue) {
		out.Error(ue.Msg)
		out.Hint(ue.Hint)
		logger.Warn(ue.Msg, causeAttr(ue.Err)...)
		return
	}
	out.Error(err.Error())
	logger.Warn("file failed", "err", err)
}

var errTooLarge = errors.New("file too large")

// hashFile returns the SHA-256 and the size of a file.
func hashFile(ctx context.Context, path string, maxMB int) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, fileError(err, "open", path)
	}
	defer f.Close() // read only: a close error changes nothing

	info, err := f.Stat()
	if err != nil {
		return "", 0, fileError(err, "read", path)
	}
	if info.IsDir() {
		return "", 0, userError(nil, path+" is a folder", "Give the files inside it instead.")
	}
	if maxMB > 0 && info.Size() > int64(maxMB)<<20 {
		return "", 0, userError(errTooLarge, fmt.Sprintf("Skipped %s: larger than %d MB", path, maxMB),
			"Raise maxFileSizeMB in the settings file to include it.")
	}

	h := sha256.New()
	n, err := io.Copy(h, &ctxReader{ctx: ctx, r: f})
	if err != nil {
		return "", 0, fileError(err, "read", path)
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

// ctxReader stops a long read as soon as the context is cancelled.
type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c *ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}
