// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/burnersen/SuperSubtitler-v2/internal/job"
	"github.com/burnersen/SuperSubtitler-v2/internal/media"
	"github.com/burnersen/SuperSubtitler-v2/internal/runtime"
	"github.com/burnersen/SuperSubtitler-v2/internal/subtitle"
)

// newRuntime makes the runtime from the settings. progress may be nil.
func newRuntime(cfg config, paths appPaths, progress runtime.Progress) (*runtime.Runtime, error) {
	m, err := runtime.Load()
	if err != nil {
		return nil, err
	}
	return runtime.New(m, runtime.Options{
		Dir: paths.RuntimeDir(), CheckFiles: cfg.CheckFiles, Newest: cfg.NewestFiles,
		EnginePath: cfg.EnginePath, FFmpegPath: cfg.FFmpegPath, Progress: progress,
	}), nil
}

func newRunner(rt *runtime.Runtime, cfg config, paths appPaths, logger *slog.Logger) *job.Runner {
	return &job.Runner{RT: rt, Threads: cfg.Threads, NoGPU: !cfg.GPU, WorkDir: paths.WorkDir(), Log: logger}
}

// loadCleaner reads the term list, writing the default one the first time.
func loadCleaner(paths appPaths, out *output, logger *slog.Logger) subtitle.Cleaner {
	p := paths.CleanerFile()
	data, err := os.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		if werr := writeFileAtomic(p, []byte(subtitle.DefaultCleanerFile), 0o644); werr != nil {
			logger.Warn("cannot write the cleaner file", "path", p, "err", werr)
		}
		return subtitle.ParseCleaner(subtitle.DefaultCleanerFile)
	}
	if err != nil {
		if out != nil {
			out.Warn("Cannot read " + p + ": subtitles are not cleaned this time.")
		}
		logger.Warn("cannot read the cleaner file", "path", p, "err", err)
		return subtitle.Cleaner{}
	}
	return subtitle.ParseCleaner(string(data))
}

// jobSettings are the settings of one file's job.
func jobSettings(cfg config, cleaner subtitle.Cleaner) job.Settings {
	return job.Settings{
		Model: cfg.Model, Channel: -1, MP4: cfg.Container == "mp4", SRTOnly: cfg.SRTOnly, Keep: media.ParseKeep(cfg.KeepSubtitles), TranslateTo: splitList(cfg.TranslateTo), OutDir: cfg.OutputFolder,
		Silence: cfg.SilenceFilter, VADThreshold: cfg.SilenceThold, VADPadMS: cfg.SilencePadMs, Other: cfg.OtherLanguages, Original: cfg.OriginalTrack,
		Beam: cfg.BeamSize, Prompt: cfg.Prompt, Cleaner: cleaner,
		Layout: subtitle.Layout{MaxCharsPerLine: cfg.MaxCharsPerLine, MaxLines: cfg.MaxLines, MaxCPS: cfg.MaxCPS,
			MinDurMs: cfg.MinDurMs, MaxDurMs: cfg.MaxDurMs, MinGapMs: cfg.MinGapMs, GapSplitMs: cfg.GapSplitMs},
	}
}

// work runs the command line over files and folders: one file after the
// other; a failed file does not stop the others, the run fails at the end.
func work(ctx context.Context, cfg config, paths appPaths, opts options, out *output, logger *slog.Logger) error {
	files, problems := collectFiles(opts.files)
	for _, p := range problems {
		out.Warn(p)
	}
	if len(files) == 0 {
		return userError(nil, "No video or audio file found in what was given",
			"Give video files (mkv, mp4, avi ...) or folders that hold them.")
	}
	_ = os.RemoveAll(paths.WorkDir()) // ignore: leftovers of an earlier run; recreated per job
	dl := &downloadPrinter{out: out}
	rt, err := newRuntime(cfg, paths, dl.progress)
	if err != nil {
		return err
	}
	names, bytes := rt.Missing(cfg.Model)
	if opts.to != nil && *opts.to != "" || opts.to == nil && cfg.TranslateTo != "" {
		n, b := rt.MissingTranslator()
		names, bytes = append(names, n...), bytes+b
	}
	if len(names) > 0 {
		out.Info(fmt.Sprintf("First use: downloading %s (%s), once.", strings.Join(names, ", "), sizeText(bytes)))
	}
	runner := newRunner(rt, cfg, paths, logger)
	s := jobSettings(cfg, loadCleaner(paths, out, logger))
	s.Language, s.Translate, s.Tracks, s.Channel, s.Force = opts.lang, opts.translate, opts.tracks, opts.channel, opts.force
	if opts.to != nil {
		s.TranslateTo = splitList(*opts.to)
	}
	s.FromSubtitle = fromSubtitle(opts.fromSub)
	if opts.music {
		s.ForMusic()
	}

	failed := 0
	for i, f := range files {
		if err := ctx.Err(); err != nil {
			return err
		}
		out.Step(fmt.Sprintf("(%d/%d) %s", i+1, len(files), f))
		start := time.Now()
		res, err := runner.Run(ctx, f, s, cliProgress(out))
		dl.reset()
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			failed++
			reportFileError(out, logger, err)
			continue
		}
		if res.Skipped {
			out.Info("Has subtitles already (" + filepath.Base(res.Subtitles[0]) + "), skipped. -force does it again.")
			continue
		}
		for _, n := range res.Notes {
			out.Info(n)
		}
		for _, sub := range append(res.Subtitles, res.Texts...) {
			out.OK(sub)
		}
		if res.Video != "" {
			out.OK(res.Video)
		}
		logger.Info("file done", "file", f, "seconds", int(time.Since(start).Seconds()), "subtitles", len(res.Subtitles))
	}
	if failed > 0 {
		return userError(nil, fmt.Sprintf("%d of %d file(s) failed", failed, len(files)),
			"The messages above say what to do for each one.")
	}
	return nil
}

// collectFiles expands folders (with their subfolders) into the files the
// program takes, in name order, each once.
func collectFiles(args []string) (files, problems []string) {
	seen := map[string]bool{}
	add := func(p string) {
		if abs, err := filepath.Abs(p); err == nil {
			p = abs
		}
		if !seen[p] {
			seen[p] = true
			files = append(files, p)
		}
	}
	for _, a := range args {
		fi, err := os.Stat(a)
		if err != nil {
			problems = append(problems, "Not found, skipped: "+a)
			continue
		}
		if !fi.IsDir() {
			if job.Takes(a) {
				add(a)
			} else {
				problems = append(problems, "Not a video or audio file, skipped: "+a)
			}
			continue
		}
		var inDir []string
		for _, m := range walkMedia(a) {
			inDir = append(inDir, m.Path)
		}
		for _, p := range inDir {
			add(p)
		}
	}
	return files, problems
}

// cliProgress prints a line when a stage begins and every 10 percent.
func cliProgress(out *output) func(job.Event) {
	var last job.Stage
	lastTrack, lastStep := -1, -1
	return func(e job.Event) {
		step := int(e.Percent) / 10
		if e.Stage == last && e.Track == lastTrack && step == lastStep {
			return
		}
		if e.Stage == job.StageDone {
			return
		}
		first := e.Stage != last || e.Track != lastTrack
		last, lastTrack, lastStep = e.Stage, e.Track, step
		if first {
			out.Info(e.Text)
		} else if e.Stage == job.StageTranscribe || e.Stage == job.StageExtract || e.Stage == job.StageTranslate {
			out.Info(fmt.Sprintf("  %d%%", step*10))
		}
	}
}

// downloadPrinter shows downloads in steps of 10 percent.
type downloadPrinter struct {
	out  *output
	mu   sync.Mutex
	what string
	step int64
}

func (d *downloadPrinter) progress(what string, done, total int64) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if what != d.what {
		d.what, d.step = what, -1
	}
	step := int64(-1)
	if total > 0 {
		step = done * 10 / total
	} else {
		step = done / (100 << 20)
	}
	if step == d.step {
		return
	}
	d.step = step
	if total > 0 {
		d.out.Info(fmt.Sprintf("Downloading %s: %d%% of %s", what, step*10, sizeText(total)))
	} else {
		d.out.Info(fmt.Sprintf("Downloading %s: %s", what, sizeText(done)))
	}
}

func (d *downloadPrinter) reset() {
	d.mu.Lock()
	d.what = ""
	d.mu.Unlock()
}

func sizeText(b int64) string {
	switch {
	case b >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(b)/(1<<30))
	case b >= 1<<20:
		return fmt.Sprintf("%d MB", b>>20)
	}
	return fmt.Sprintf("%d KB", b>>10)
}

// setupRuntime downloads everything now (for a server, or before going
// offline): engine, FFmpeg, the chosen model, the translating one and the
// silence filter.
func setupRuntime(ctx context.Context, cfg config, paths appPaths, out *output, logger *slog.Logger) error {
	dl := &downloadPrinter{out: out}
	rt, err := newRuntime(cfg, paths, dl.progress)
	if err != nil {
		return err
	}
	out.Step("Getting everything ready: speech engine, FFmpeg, speech models")
	if _, _, err := rt.FFmpeg(ctx); err != nil {
		return err
	}
	out.OK("FFmpeg")
	if _, err := rt.Engine(ctx); err != nil {
		return err
	}
	out.OK("Speech engine")
	keys := []string{cfg.Model, runtime.VADModel}
	if cfg.Model != "best" {
		keys = append(keys, "best")
	}
	for _, k := range keys {
		if _, err := rt.ModelPath(ctx, k); err != nil {
			return err
		}
		out.OK("Speech model " + k)
	}
	if cfg.TranslateTo != "" {
		if _, _, err := rt.Translator(ctx); err != nil {
			return err
		}
		out.OK("Translator")
	}
	logger.Info("setup done")
	out.OK("Everything is there. The program now works without the internet.")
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

// splitList splits "de,fr" into its parts; nil for "".
func splitList(v string) []string {
	if v == "" {
		return nil
	}
	return strings.Split(v, ",")
}

// fromSubtitle turns -fromsub 2 into "#2" (the second subtitle track);
// anything else is the path of an .srt file.
func fromSubtitle(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	if _, err := strconv.Atoi(strings.TrimPrefix(v, "#")); err == nil {
		return "#" + strings.TrimPrefix(v, "#")
	}
	return v
}
