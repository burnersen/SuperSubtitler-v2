// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package main

// Downloads of other programs (ffmpeg, rclone, Python, ...). Delete this file
// if the tool downloads nothing.
//
// Rule (dev-starterkit 08-security.md): every file that is downloaded and
// then run is pinned by version, size and SHA-256. "latest" is never
// downloaded and run: a rolling build changes under your feet, and a
// compromised mirror would go unnoticed.

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
)

// pinnedFile is one download that is accepted only if size and SHA-256 match.
// Keep the list of pinned files in one place (a table in code, or a JSON file
// like SuperSubtitler's runtime.json) together with version and license.
type pinnedFile struct {
	Name    string // shown to the user, e.g. "FFmpeg 8.1.2"
	URL     string
	Size    int64
	SHA256  string // lower case hex
	License string // e.g. "LGPL-2.1"; listed in THIRD_PARTY_NOTICES.md
}

// newHTTPClient never hangs forever: every phase has a limit. The body has no
// overall limit (large files on slow lines); cancel the context to stop.
func newHTTPClient() *http.Client {
	return &http.Client{
		Transport: &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			DialContext:           (&net.Dialer{Timeout: 30 * time.Second}).DialContext,
			TLSHandshakeTimeout:   30 * time.Second,
			ResponseHeaderTimeout: 60 * time.Second,
			IdleConnTimeout:       90 * time.Second,
		},
	}
}

// downloadVerified fetches f into dest. It writes to dest.part first and
// renames only after size and checksum matched: dest is either the complete,
// checked file or untouched.
func downloadVerified(ctx context.Context, client *http.Client, f pinnedFile, dest string) (err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.URL, nil)
	if err != nil {
		return fmt.Errorf("download %s: %w", f.Name, err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return netError(err, f.Name)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return userError(fmt.Errorf("HTTP %s from %s", resp.Status, hostOf(f.URL)),
			"Cannot download "+f.Name, "The server refused it right now. Try again later.")
	}

	part := dest + ".part"
	out, err := os.Create(part)
	if err != nil {
		return fileError(err, "create", part)
	}
	defer func() {
		out.Close() // closed below on success; this only cleans up
		if err != nil {
			os.Remove(part) // a broken download never stays behind
		}
	}()

	h := sha256.New()
	// Read one byte more than expected, so a larger file is noticed.
	n, err := io.Copy(io.MultiWriter(out, h), io.LimitReader(resp.Body, f.Size+1))
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return netError(err, f.Name)
	}
	if n != f.Size {
		return userError(fmt.Errorf("got %d bytes, expected %d", n, f.Size),
			"The download of "+f.Name+" is incomplete or not the expected file",
			"Nothing was installed. Try again; if it keeps failing, please report it.")
	}
	if got := hex.EncodeToString(h.Sum(nil)); !strings.EqualFold(got, f.SHA256) {
		return userError(fmt.Errorf("SHA-256 %s, expected %s", got, f.SHA256),
			"The download of "+f.Name+" does not match its checksum",
			"Nothing was installed. The file was damaged on the way or changed on the server. Please report it.")
	}
	if err = out.Close(); err != nil {
		return fileError(err, "write", part)
	}
	if err = os.Rename(part, dest); err != nil {
		return fileError(err, "save", dest)
	}
	return nil
}

// netError explains the usual network problems. The technical text stays
// in the error for the log.
func netError(err error, what string) error {
	var dnsErr *net.DNSError
	var certErr *x509.UnknownAuthorityError
	var netErr net.Error
	switch {
	case errors.Is(err, context.Canceled):
		return err
	case errors.As(err, &dnsErr):
		return userError(err, "Cannot download "+what+": the server name was not found",
			"Check the internet connection.")
	case errors.As(err, &certErr):
		return userError(err, "Cannot download "+what+": the connection is not trusted",
			"A virus scanner or company proxy may be intercepting it. Try another network.")
	case errors.As(err, &netErr) && netErr.Timeout():
		return userError(err, "Cannot download "+what+": the server does not answer",
			"Check the internet connection and try again.")
	default:
		return userError(err, "Cannot download "+what,
			"Check the internet connection and try again.")
	}
}

func hostOf(url string) string {
	rest := strings.TrimPrefix(strings.TrimPrefix(url, "https://"), "http://")
	host, _, _ := strings.Cut(rest, "/")
	return host
}
