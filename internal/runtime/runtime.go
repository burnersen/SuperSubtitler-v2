// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

// Package runtime gets the files the program needs besides itself: the
// speech engine, FFmpeg and the speech models (kit 08, S4).
//
// Every file is pinned in runtime.json by size and SHA-256 and comes first
// from the own mirror (release "runtime" of this repository), then from its
// original source. A file the user put into the downloads folder (or next
// to the program) is taken instead of a download when it is the pinned one.
// With CheckFiles off, any file of that name is taken: for users who want
// newer versions than the pinned ones. Own programs can be named directly
// (EnginePath, FFmpegPath; FFmpegPath "system" takes the one on the PATH).
package runtime

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/burnersen/SuperSubtitler-v2/internal/userr"
)

//go:embed runtime.json
var manifestJSON []byte

// File is one pinned download.
type File struct {
	File    string   `json:"file"`
	Size    int64    `json:"size"`
	SHA256  string   `json:"sha256"`
	Version string   `json:"version,omitempty"`
	Build   string   `json:"build,omitempty"`
	Source  string   `json:"source,omitempty"`
	URLs    []string `json:"urls"`
	Latest  string   `json:"latest,omitempty"` // the newest of the original, unchecked (Options.Newest)
}

// Model is a speech model; DTW names the engine's preset for exact word
// times (empty: none).
type Model struct {
	File
	Name      string `json:"name"`
	DTW       string `json:"dtw,omitempty"`
	Translate bool   `json:"translate"` // can translate into English
}

type component struct {
	Version string          `json:"version"`
	License string          `json:"license"`
	Source  string          `json:"source"`
	Builds  map[string]File `json:"builds"`
}

// Manifest is runtime.json.
type Manifest struct {
	Engine component        `json:"engine"`
	FFmpeg component        `json:"ffmpeg"`
	Models map[string]Model `json:"models"`
	// Translator (llama.cpp with translate/) and its model (MADLAD-400)
	// translate subtitles into other languages; loaded only when wanted.
	Translator  component `json:"translator"`
	Translation Model     `json:"translation"`
}

// Load reads the embedded runtime.json.
func Load() (*Manifest, error) {
	var m Manifest
	if err := json.Unmarshal(manifestJSON, &m); err != nil {
		return nil, fmt.Errorf("runtime.json: %w", err)
	}
	return &m, nil
}

// Platform is the key of this computer in runtime.json: "linux-amd64".
func Platform() string { return goruntime.GOOS + "-" + goruntime.GOARCH }

// ffmpegPlatform: Windows on ARM runs the x64 FFmpeg through its emulation
// (there is no ARM64 build of the pinned release).
func ffmpegPlatform() string {
	if goruntime.GOOS == "windows" {
		return "windows"
	}
	return Platform()
}

// ModelKeys lists the speech models (not the silence model) by size.
func (m *Manifest) ModelKeys() []string {
	var keys []string
	for k := range m.Models {
		if k != VADModel {
			keys = append(keys, k)
		}
	}
	sort.Slice(keys, func(i, j int) bool { return m.Models[keys[i]].Size < m.Models[keys[j]].Size })
	return keys
}

// VADModel is the key of the silence filter's model.
const VADModel = "vad"

// Progress tells how far a download is; total is the pinned size.
type Progress func(what string, done, total int64)

// Options of a Runtime, from the settings.
type Options struct {
	Dir        string // where everything is kept: <data>/runtime
	CheckFiles bool   // false: files put there by hand are taken unchecked
	EnginePath string // an own ssv2-engine; "" the pinned engine
	FFmpegPath string // an own ffmpeg; "system" the one on the PATH; "" the pinned one
	Newest     bool   // the newest FFmpeg and models of their original source, unchecked
	Progress   Progress
}

// Runtime hands out the paths of engine, FFmpeg and models, installing
// them first where needed. Safe for several jobs at once.
type Runtime struct {
	m   *Manifest
	opt Options
	mu  sync.Mutex
	// checked remembers files whose SHA-256 matched, by size and time, so a
	// model of a gigabyte is not read again for every video.
	checkedMu sync.Mutex
	checked   map[string]string
}

// New makes a Runtime.
func New(m *Manifest, opt Options) *Runtime { return &Runtime{m: m, opt: opt} }

// Manifest is the pinned list.
func (r *Runtime) Manifest() *Manifest { return r.m }

// DownloadsDir is where a user may put files by hand.
func (r *Runtime) DownloadsDir() string { return filepath.Join(r.opt.Dir, "downloads") }

func exeName(name string) string {
	if goruntime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

// Engine returns the path of ssv2-engine (engine/ssv2-engine.cpp).
func (r *Runtime) Engine(ctx context.Context) (string, error) {
	if r.opt.EnginePath != "" {
		if _, err := os.Stat(r.opt.EnginePath); err != nil {
			return "", userr.New(err, "The speech engine of the setting enginePath is not there: "+r.opt.EnginePath,
				"Correct the path in the settings, or empty it to use the built-in engine.")
		}
		return r.opt.EnginePath, nil
	}
	b, ok := r.m.Engine.Builds[Platform()]
	if !ok || b.Size == 0 {
		return "", userr.New(nil, "There is no speech engine for this computer ("+Platform()+") yet",
			"Build whisper.cpp yourself and name its ssv2-engine in the setting enginePath.")
	}
	home := filepath.Join(r.opt.Dir, "engine", archiveBase(b.File))
	exe := filepath.Join(home, exeName("ssv2-engine"))
	err := r.installArchive(ctx, "speech engine "+r.m.Engine.Version, b, home, func(name string) (string, bool) {
		return flatName(name), true
	}, exe)
	if err != nil {
		return "", err
	}
	return exe, nil
}

// FFmpeg returns the paths of ffmpeg and ffprobe.
func (r *Runtime) FFmpeg(ctx context.Context) (ffmpeg, ffprobe string, err error) {
	switch r.opt.FFmpegPath {
	case "system":
		ffmpeg, err = exec.LookPath(exeName("ffmpeg"))
		if err == nil {
			ffprobe, err = exec.LookPath(exeName("ffprobe"))
		}
		if err != nil {
			return "", "", userr.New(err, "FFmpeg is not installed on this computer (setting ffmpegPath=system)",
				"Install it (Linux: sudo apt install ffmpeg), or empty the setting to use the built-in one.")
		}
		return ffmpeg, ffprobe, nil
	case "":
	default:
		ffmpeg = r.opt.FFmpegPath
		ffprobe = filepath.Join(filepath.Dir(ffmpeg), exeName("ffprobe"))
		for _, p := range []string{ffmpeg, ffprobe} {
			if _, err := os.Stat(p); err != nil {
				return "", "", userr.New(err, "FFmpeg of the setting ffmpegPath is incomplete: "+p+" is missing",
					"ffprobe must be in the same folder as ffmpeg. Correct the setting, or empty it to use the built-in FFmpeg.")
			}
		}
		return ffmpeg, ffprobe, nil
	}
	b, ok := r.m.FFmpeg.Builds[ffmpegPlatform()]
	if !ok {
		return "", "", userr.New(nil, "There is no FFmpeg for this computer ("+Platform()+")",
			"Install FFmpeg yourself and set ffmpegPath=system in the settings.")
	}
	version := r.m.FFmpeg.Version
	if r.opt.Newest && b.Latest != "" {
		b, version = newest(b), "newest"
	}
	home := filepath.Join(r.opt.Dir, "ffmpeg", version+"-"+ffmpegPlatform())
	ffmpeg, ffprobe = filepath.Join(home, exeName("ffmpeg")), filepath.Join(home, exeName("ffprobe"))
	err = r.installArchive(ctx, "FFmpeg "+r.m.FFmpeg.Version, b, home, func(name string) (string, bool) {
		base := flatName(name)
		if base == exeName("ffmpeg") || base == exeName("ffprobe") {
			return base, strings.Contains(name, "/bin/")
		}
		if base == "LICENSE" || base == "LICENSE.txt" {
			return "LICENSE.txt", strings.Count(strings.Trim(name, "/"), "/") == 1
		}
		return "", false
	}, ffmpeg, ffprobe)
	return ffmpeg, ffprobe, err
}

// ModelPath returns the path of a model by its key, or the file itself
// when key is the path of an own model file.
func (r *Runtime) ModelPath(ctx context.Context, key string) (string, error) {
	if strings.ContainsAny(key, `/\`) || strings.HasSuffix(key, ".bin") {
		if _, err := os.Stat(key); err != nil {
			return "", userr.New(err, "The model file "+key+" is not there", "Correct the setting model, or choose fast, balanced or best.")
		}
		return key, nil
	}
	m, ok := r.m.Models[key]
	if !ok {
		return "", userr.New(nil, "Unknown model "+key, "Choose one of: "+strings.Join(r.m.ModelKeys(), ", ")+".")
	}
	if r.opt.Newest && m.Latest != "" {
		return r.modelFile(ctx, "speech model "+m.Name, newest(m.File), filepath.Join(r.opt.Dir, "models", "newest"))
	}
	return r.modelFile(ctx, "speech model "+m.Name, m.File, filepath.Join(r.opt.Dir, "models"))
}

// modelFile returns the path of model file f in dir, obtaining it first.
func (r *Runtime) modelFile(ctx context.Context, what string, f File, dir string) (string, error) {
	target := filepath.Join(dir, f.File)
	r.mu.Lock()
	defer r.mu.Unlock()
	if ok, _ := r.acceptable(target, f); ok {
		return target, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", userr.New(err, "Cannot create the folder "+dir, "Check that the program may write there.")
	}
	src, err := r.obtain(ctx, what, f)
	if err != nil {
		return "", err
	}
	if src != target {
		if err := moveFile(src, target); err != nil {
			return "", userr.New(err, "Cannot save the model in "+dir, "Check the free space and that the program may write there.")
		}
	}
	return target, nil
}

// Translator returns the paths of ssv2-translate (translate/) and of its
// model, installing both first where needed.
func (r *Runtime) Translator(ctx context.Context) (exe, model string, err error) {
	b, ok := r.m.Translator.Builds[Platform()]
	if !ok || b.Size == 0 {
		return "", "", userr.New(nil, "There is no translator for this computer ("+Platform()+") yet",
			"Leave the setting translateTo empty; the subtitles are then made in the spoken language only.")
	}
	home := filepath.Join(r.opt.Dir, "translator", archiveBase(b.File))
	exe = filepath.Join(home, exeName("ssv2-translate"))
	err = r.installArchive(ctx, "translator "+r.m.Translator.Version, b, home, func(name string) (string, bool) {
		return flatName(name), true
	}, exe)
	if err != nil {
		return "", "", err
	}
	m := r.m.Translation
	model, err = r.modelFile(ctx, "translation model "+m.Name, m.File, filepath.Join(r.opt.Dir, "models"))
	return exe, model, err
}

// MissingTranslator lists what still has to be downloaded to translate.
func (r *Runtime) MissingTranslator() (names []string, bytes int64) {
	b := r.m.Translator.Builds[Platform()]
	if _, err := os.Stat(filepath.Join(r.opt.Dir, "translator", archiveBase(b.File), installedMarker)); err != nil {
		names, bytes = append(names, "translator"), bytes+b.Size
	}
	m := r.m.Translation
	if _, err := os.Stat(filepath.Join(r.opt.Dir, "models", m.File.File)); err != nil {
		names, bytes = append(names, "translation model "+m.Name), bytes+m.Size
	}
	return names, bytes
}

func archiveBase(file string) string {
	return strings.TrimSuffix(strings.TrimSuffix(file, ".zip"), ".tar.gz")
}

// Missing lists what still has to be downloaded for a run with model key,
// with the sizes, for a question before a long download.
func (r *Runtime) Missing(key string) (names []string, bytes int64) {
	add := func(name string, f File, ok bool) {
		if !ok {
			names = append(names, name)
			bytes += f.Size
		}
	}
	if r.opt.EnginePath == "" {
		b := r.m.Engine.Builds[Platform()]
		_, err := os.Stat(filepath.Join(r.opt.Dir, "engine", archiveBase(b.File), installedMarker))
		add("speech engine", b, err == nil)
	}
	if r.opt.FFmpegPath == "" {
		b := r.m.FFmpeg.Builds[ffmpegPlatform()]
		_, err := os.Stat(filepath.Join(r.opt.Dir, "ffmpeg", r.m.FFmpeg.Version+"-"+ffmpegPlatform(), installedMarker))
		add("FFmpeg", b, err == nil)
	}
	for _, k := range []string{key, VADModel} {
		if m, ok := r.m.Models[k]; ok {
			_, err := os.Stat(filepath.Join(r.opt.Dir, "models", m.File.File))
			add("speech model "+m.Name, m.File, err == nil)
		}
	}
	return names, bytes
}

const installedMarker = "installed.txt"

// installArchive unpacks archive b into home, once: home counts only with
// its marker, so a half unpacked folder is unpacked again.
func (r *Runtime) installArchive(ctx context.Context, what string, b File, home string, keep func(string) (string, bool), must ...string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, err := os.Stat(filepath.Join(home, installedMarker)); err == nil {
		return nil
	}
	parent := filepath.Dir(home)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return userr.New(err, "Cannot create the folder "+parent, "Check that the program may write there.")
	}
	archive, err := r.obtain(ctx, what, b)
	if err != nil {
		return err
	}
	fresh, err := os.MkdirTemp(parent, ".unpack-")
	if err != nil {
		return userr.New(err, "Cannot unpack "+what, "Check the free space.")
	}
	defer os.RemoveAll(fresh) // ignore: gone after the rename, else a leftover
	if err := unpack(archive, fresh, keep); err != nil {
		return userr.New(err, "Cannot unpack "+what, "The file may be damaged: delete "+archive+" and try again.")
	}
	for _, m := range must {
		if _, err := os.Stat(filepath.Join(fresh, filepath.Base(m))); err != nil {
			return userr.New(err, what+" is incomplete: "+filepath.Base(m)+" is missing in "+b.File, "Please report it.")
		}
	}
	if err := os.WriteFile(filepath.Join(fresh, installedMarker), []byte(b.File+"\n"+b.SHA256+"\n"), 0o644); err != nil {
		return userr.New(err, "Cannot unpack "+what, "Check the free space.")
	}
	_ = os.RemoveAll(home) // ignore: an unfinished install; Rename says if it is in the way
	if err := os.Rename(fresh, home); err != nil {
		return userr.New(err, "Cannot install "+what+" into "+home, "Close other copies of the program and try again.")
	}
	dropOthers(parent, home)
	return nil
}

// dropOthers removes other versions in a folder of engine or FFmpeg.
func dropOthers(parent, keep string) {
	entries, err := os.ReadDir(parent)
	if err != nil {
		return
	}
	for _, e := range entries {
		if p := filepath.Join(parent, e.Name()); p != keep && !strings.HasPrefix(e.Name(), ".unpack-") {
			_ = os.RemoveAll(p) // ignore: tried again after the next install
		}
	}
}

// obtain returns the path of the checked file f: one put there by hand, or
// a download. A downloaded archive stays in the downloads folder only as
// long as it is needed.
func (r *Runtime) obtain(ctx context.Context, what string, f File) (string, error) {
	for _, dir := range r.handDirs() {
		p := filepath.Join(dir, f.File)
		if ok, err := r.acceptable(p, f); ok {
			return p, nil
		} else if err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", userr.New(err, p+" is not the expected file", "Delete it, or set checkFiles=false in the settings to use it anyway.")
		}
	}
	dir := r.DownloadsDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", userr.New(err, "Cannot create the folder "+dir, "Check that the program may write there.")
	}
	var progress func(done, total int64)
	if r.opt.Progress != nil {
		progress = func(done, total int64) { r.opt.Progress(what, done, total) }
	}
	return download(ctx, dir, what, f, progress)
}

// handDirs: where files put there by hand are looked for.
func (r *Runtime) handDirs() []string {
	dirs := []string{r.DownloadsDir()}
	if exe, err := os.Executable(); err == nil {
		dirs = append(dirs, filepath.Dir(exe))
	}
	return slices.Compact(dirs)
}

// newest turns a pinned file into the newest one of its original source:
// one address, no size and checksum to compare (Size -1).
func newest(f File) File {
	name := flatName(f.Latest)
	return File{File: name, Size: -1, URLs: []string{f.Latest}, Version: "newest"}
}

// acceptable: p is f (size and SHA-256), or any file of that name when
// CheckFiles is off. The error says why not.
func (r *Runtime) acceptable(p string, f File) (bool, error) {
	fi, err := os.Stat(p)
	if err != nil {
		return false, err
	}
	if !r.opt.CheckFiles || f.Size < 0 {
		return true, nil
	}
	if fi.Size() != f.Size {
		return false, fmt.Errorf("size %d, expected %d", fi.Size(), f.Size)
	}
	stamp := fmt.Sprintf("%d %d %s", fi.Size(), fi.ModTime().UnixNano(), strings.ToLower(f.SHA256))
	r.checkedMu.Lock()
	known := r.checked[p] == stamp
	r.checkedMu.Unlock()
	if known {
		return true, nil
	}
	sum, err := fileSHA256(p)
	if err != nil {
		return false, err
	}
	if !strings.EqualFold(sum, f.SHA256) {
		return false, fmt.Errorf("SHA-256 %s, expected %s", sum, f.SHA256)
	}
	r.checkedMu.Lock()
	if r.checked == nil {
		r.checked = map[string]string{}
	}
	r.checked[p] = stamp
	r.checkedMu.Unlock()
	return true, nil
}

func moveFile(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close() // read only
	tmp := dst + ".part"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := out.ReadFrom(in); err != nil {
		out.Close() // ignore: the error above counts
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}
