// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package runtime

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/ulikunitz/xz"
)

// maxUnpacked keeps a damaged archive from filling the disk.
const maxUnpacked = 2 << 30

// flatName is the last part of a name in an archive.
func flatName(name string) string {
	return path.Base(path.Clean("/" + strings.ReplaceAll(name, `\`, "/")))
}

// unpack writes the files keep accepts (under the name it returns) flat
// into dir. Only regular files: links and folders are skipped, and no name
// can leave dir.
func unpack(archive, dir string, keep func(name string) (string, bool)) error {
	switch {
	case strings.HasSuffix(archive, ".zip"):
		return unzip(archive, dir, keep)
	case strings.HasSuffix(archive, ".tar.gz"), strings.HasSuffix(archive, ".tgz"):
		return untar(archive, dir, keep, func(r io.Reader) (io.Reader, error) { return gzip.NewReader(r) })
	case strings.HasSuffix(archive, ".tar.xz"):
		return untar(archive, dir, keep, func(r io.Reader) (io.Reader, error) { return xz.NewReader(r) })
	}
	return fmt.Errorf("unknown kind of archive: %s", filepath.Base(archive))
}

func safeName(name string) (string, bool) {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\:`) {
		return "", false
	}
	return name, true
}

func unzip(archive, dir string, keep func(string) (string, bool)) error {
	r, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer r.Close() // read only
	for _, f := range r.File {
		if !f.Mode().IsRegular() {
			continue
		}
		name, ok := keep("/" + strings.ReplaceAll(f.Name, `\`, "/"))
		if name, ok = safeName(name); !ok {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		err = writeOut(filepath.Join(dir, name), rc, f.Mode().Perm()|0o600)
		_ = rc.Close() // ignore: read only
		if err != nil {
			return err
		}
	}
	return nil
}

func untar(archive, dir string, keep func(string) (string, bool), decompress func(io.Reader) (io.Reader, error)) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close() // read only
	d, err := decompress(bufio.NewReaderSize(f, 1<<20))
	if err != nil {
		return err
	}
	tr := tar.NewReader(d)
	links := map[string]string{} // a.so.1 -> a.so.1.9.6: copied once the target is out
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		switch h.Typeflag {
		case tar.TypeReg:
			name, ok := keep("/" + h.Name)
			if name, ok = safeName(name); !ok {
				continue
			}
			if err := writeOut(filepath.Join(dir, name), tr, os.FileMode(h.Mode).Perm()|0o600); err != nil {
				return err
			}
		case tar.TypeSymlink:
			// The engine's libraries come as libX.so -> libX.so.1 -> libX.so.1.9.6.
			name, ok := keep("/" + h.Name)
			if name, ok = safeName(name); ok {
				if target, ok := safeName(flatName(h.Linkname)); ok {
					links[name] = target
				}
			}
		}
	}
	// Copies instead of links: works on every file system, and the
	// folder can be moved as a whole.
	for i := 0; i < 4 && len(links) > 0; i++ {
		for name, target := range links {
			src, err := os.Open(filepath.Join(dir, target))
			if err != nil {
				continue // its target is itself a link, done in the next round
			}
			err = writeOut(filepath.Join(dir, name), src, 0o755)
			_ = src.Close() // ignore: read only
			if err != nil {
				return err
			}
			delete(links, name)
		}
	}
	return nil
}

func writeOut(target string, r io.Reader, perm os.FileMode) error {
	out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, perm)
	if err != nil {
		return err
	}
	n, err := io.Copy(out, io.LimitReader(r, maxUnpacked+1))
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil && n > maxUnpacked {
		err = errors.New("a file in the archive is too large")
	}
	return err
}
