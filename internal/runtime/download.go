// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package runtime

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/burnersen/SuperSubtitler-v2/internal/userr"
)

// stallAfter ends a download that brings no byte for this long; a slow
// line may take as long as it needs otherwise.
const stallAfter = time.Minute

// errChecksum: a file that is not the pinned one.
var errChecksum = errors.New("the file does not have the size and checksum built into the program")

// client is the one for downloads; tests change it.
var client = &http.Client{
	Transport: &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 30 * time.Second}).DialContext,
		TLSHandshakeTimeout:   30 * time.Second,
		ResponseHeaderTimeout: 60 * time.Second,
		IdleConnTimeout:       90 * time.Second,
	},
}

// download fetches f into dir and returns its path. Each address in turn;
// a file counts only with the pinned size and SHA-256, whichever address
// it came from. It is written to a temporary file first and renamed once
// checked, so two copies of the program never see half a file.
func download(ctx context.Context, dir, what string, f File, progress func(done, total int64)) (string, error) {
	target := filepath.Join(dir, f.File)
	var problems []string
	for _, u := range f.URLs {
		part, err := os.CreateTemp(dir, f.File+".*.part")
		if err != nil {
			return "", userr.New(err, "Cannot download "+what, "Check the free space and that the program may write to "+dir+".")
		}
		sum, err := fetch(ctx, u, part, f.Size, progress)
		name := part.Name()
		if cerr := part.Close(); err == nil {
			err = cerr
		}
		if err == nil && f.Size >= 0 && !strings.EqualFold(sum, f.SHA256) {
			err = errChecksum
		}
		if err == nil {
			_ = os.Remove(target) // ignore: a damaged file of an earlier try; Rename says if it is in the way
			if err := os.Rename(name, target); err != nil {
				os.Remove(name)
				return "", userr.New(err, "Cannot save "+what, "Check that the program may write to "+dir+".")
			}
			return target, nil
		}
		os.Remove(name)
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		problems = append(problems, short(u)+": "+err.Error())
	}
	return "", userr.New(errors.New(strings.Join(problems, "; ")), "Cannot download "+what,
		"Check the internet connection and try again. You can also put "+f.File+" into "+dir+" yourself.")
}

// short is an address for the log: host and path, no query.
func short(u string) string {
	p, err := url.Parse(u)
	if err != nil {
		return "?"
	}
	return p.Host + p.Path
}

func fetch(ctx context.Context, u string, out io.Writer, size int64, progress func(done, total int64)) (string, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stall := time.AfterFunc(stallAfter, cancel)
	defer stall.Stop()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close() // read only
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	if size >= 0 && resp.ContentLength >= 0 && resp.ContentLength != size {
		return "", errChecksum
	}
	h := sha256.New()
	var done int64
	buf := make([]byte, 256<<10)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			stall.Reset(stallAfter)
			done += int64(n)
			if size >= 0 && done > size {
				return "", errChecksum
			}
			if _, err := out.Write(buf[:n]); err != nil {
				return "", err
			}
			h.Write(buf[:n])
			if progress != nil {
				progress(done, size)
			}
		}
		if errors.Is(rerr, io.EOF) {
			break
		}
		if rerr != nil {
			if ctx.Err() != nil {
				return "", fmt.Errorf("the download stopped: %w", rerr)
			}
			return "", rerr
		}
	}
	if size >= 0 && done != size {
		return "", errChecksum
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func fileSHA256(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close() // read only
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
