// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

// Package job is the work for one file, the same for the command line, the
// web page and the watched folder: read the file, find the language of
// every audio track, pick the tracks, transcribe them, write the subtitles
// and the video with the subtitles inside.
package job

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/burnersen/SuperSubtitler-v2/internal/engine"
	"github.com/burnersen/SuperSubtitler-v2/internal/lang"
	"github.com/burnersen/SuperSubtitler-v2/internal/media"
	"github.com/burnersen/SuperSubtitler-v2/internal/runtime"
	"github.com/burnersen/SuperSubtitler-v2/internal/subtitle"
	"github.com/burnersen/SuperSubtitler-v2/internal/userr"
)

// Settings of one run.
type Settings struct {
	Model        string // runtime model key or own file
	Language     string // forced source language; "" detect
	Translate    bool   // subtitles in English (Whisper's own translation)
	Tracks       []int  // audio ordinals; nil: the best of every language
	Channel      int    // a single physical channel; -1 the usual mix
	MP4          bool   // MP4 instead of MKV
	SRTOnly      bool   // no video file
	OutDir       string // "" next to the source
	Force        bool   // do it again even when the results are there
	Silence      bool   // the silence filter
	VADThreshold float64
	VADPadMS     int
	Beam         int
	Prompt       string
	Layout       subtitle.Layout
	Cleaner      subtitle.Cleaner
}

// Stage of a job, for progress and the web page.
type Stage string

// The stages in order.
const (
	StagePrepare    Stage = "prepare" // downloading engine, FFmpeg, models
	StageDetect     Stage = "detect"  // finding the languages
	StageExtract    Stage = "extract" // reading the sound of a track
	StageTranscribe Stage = "transcribe"
	StageWrite      Stage = "write" // subtitles and video
	StageDone       Stage = "done"
)

// Event tells how far a job is.
type Event struct {
	Stage   Stage
	Track   int     // 1-based track being worked on, 0 for the file
	Tracks  int     // how many tracks this file gets subtitles for
	Percent float64 // of the stage, 0..100
	Text    string  // for people, English
}

// Result of a job.
type Result struct {
	Subtitles []string // .srt files written
	Video     string   // the video with subtitles, "" without
	Notes     []string // things the user should know (MKV instead of MP4 ...)
	Skipped   bool     // the results were there already
}

// Runner does jobs.
type Runner struct {
	RT      *runtime.Runtime
	Threads int
	NoGPU   bool
	WorkDir string // temporary files; emptied per job
	Log     *slog.Logger
}

// Video and audio files the program takes.
var (
	VideoExt = []string{".mkv", ".mp4", ".mov", ".m4v", ".avi", ".ts", ".m2ts", ".mts", ".webm", ".mpg", ".mpeg", ".wmv", ".flv", ".3gp", ".vob"}
	AudioExt = []string{".m4a", ".mp3", ".wav", ".flac", ".aac", ".ogg", ".opus", ".m4b", ".wma", ".mka"}
)

// Takes says whether path looks like a file the program works on, and not
// like one it wrote itself.
func Takes(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	base := strings.ToLower(filepath.Base(path))
	if strings.Contains(base, ".subbed.") || strings.Contains(base, ".part.") || strings.HasPrefix(base, ".") {
		return false
	}
	for _, e := range append(VideoExt, AudioExt...) {
		if ext == e {
			return true
		}
	}
	return false
}

// TrackInfo describes one audio track for a choice on the page.
type TrackInfo struct {
	Ordinal   int     `json:"ordinal"`
	Label     string  `json:"label"`
	LabelDE   string  `json:"labelDe"`
	Tag       string  `json:"tag"`       // language of the file's tag
	Detected  string  `json:"detected"`  // language the engine heard
	Sure      float64 `json:"sure"`      // 0..1
	Side      bool    `json:"side"`      // commentary, audio description
	Suggested bool    `json:"suggested"` // picked by default
}

// Plan is what a file holds and what the program suggests.
type Plan struct {
	Path     string      `json:"path"`
	Video    bool        `json:"video"`
	Duration float64     `json:"duration"`
	Tracks   []TrackInfo `json:"tracks"`
}

// Analyse reads a file and detects the language of every audio track.
func (r *Runner) Analyse(ctx context.Context, path string, s Settings, emit func(Event)) (*Plan, error) {
	tools, eng, model, err := r.prepare(ctx, s, emit)
	if err != nil {
		return nil, err
	}
	info, err := media.Probe(ctx, tools, path)
	if err != nil {
		return nil, err
	}
	audio := info.Audio()
	if len(audio) == 0 {
		return nil, userr.New(nil, path+" has no sound", "There is nothing to subtitle in it.")
	}
	work, done, err := r.workDir()
	if err != nil {
		return nil, err
	}
	defer done()
	plan := &Plan{Path: path, Video: info.HasVideo(), Duration: info.Duration}
	var tracks []media.Track
	for i, st := range audio {
		emit(Event{Stage: StageDetect, Track: i + 1, Tracks: len(audio), Percent: float64(i) * 100 / float64(len(audio)),
			Text: fmt.Sprintf("Listening to track %d of %d", i+1, len(audio))})
		t := media.Track{Ordinal: i, Stream: st, Lang: st.Lang()}
		if s.Language != "" {
			t.Lang = lang.Code(s.Language)
		} else if g, err := r.detect(ctx, tools, eng, model, info, st, i, s.Channel, work); err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			r.Log.Warn("language detection failed", "file", path, "track", i+1, "err", err)
		} else if g.Lang != "" {
			t.Lang, t.Sure = g.Lang, g.Sure
		}
		tracks = append(tracks, t)
	}
	suggested := map[int]bool{}
	for _, o := range media.BestPerLanguage(tracks) {
		suggested[o] = true
	}
	for _, t := range tracks {
		plan.Tracks = append(plan.Tracks, TrackInfo{
			Ordinal: t.Ordinal, Label: t.Stream.Label(false), LabelDE: t.Stream.Label(true),
			Tag: t.Stream.Lang(), Detected: t.Lang, Sure: t.Sure, Side: t.Stream.SideTrack(), Suggested: suggested[t.Ordinal],
		})
	}
	return plan, nil
}

// detect takes three samples of 30 seconds (at a fifth, half and four
// fifths of the film, where people talk) and lets the engine vote.
func (r *Runner) detect(ctx context.Context, tools media.Tools, eng *engine.Engine, model string, info *media.Info, st media.Stream, ordinal, channel int, work string) (engine.Guess, error) {
	sample := filepath.Join(work, fmt.Sprintf("detect-%d.f32", ordinal))
	d := info.Duration
	starts := []float64{0}
	if d > 120 {
		starts = []float64{d * 0.2, d * 0.5, d * 0.8}
	}
	var parts []string
	for k, st0 := range starts {
		p := filepath.Join(work, fmt.Sprintf("detect-%d-%d.f32", ordinal, k))
		if err := media.ExtractRaw(ctx, tools, info.Path, st, ordinal, channel, st0, 30, p, nil); err != nil {
			return engine.Guess{}, err
		}
		parts = append(parts, p)
	}
	if err := concat(parts, sample); err != nil {
		return engine.Guess{}, err
	}
	var offsets []int
	for k := range starts {
		offsets = append(offsets, k*30000)
	}
	return eng.Detect(ctx, model, sample, offsets)
}

// prepare gets FFmpeg, the engine and the models, downloading them first
// when needed.
func (r *Runner) prepare(ctx context.Context, s Settings, emit func(Event)) (media.Tools, *engine.Engine, string, error) {
	emit(Event{Stage: StagePrepare, Text: "Getting the speech engine and FFmpeg ready"})
	ff, fp, err := r.RT.FFmpeg(ctx)
	if err != nil {
		return media.Tools{}, nil, "", err
	}
	exe, err := r.RT.Engine(ctx)
	if err != nil {
		return media.Tools{}, nil, "", err
	}
	model, err := r.RT.ModelPath(ctx, r.modelKey(s))
	if err != nil {
		return media.Tools{}, nil, "", err
	}
	eng := &engine.Engine{Path: exe, Threads: r.Threads, NoGPU: r.NoGPU, Log: logWriter{r.Log}}
	return media.Tools{FFmpeg: ff, FFprobe: fp}, eng, model, nil
}

// modelKey: translating needs a model that can (large-v3-turbo cannot).
func (r *Runner) modelKey(s Settings) string {
	key := s.Model
	m := r.RT.Manifest()
	if s.Translate {
		if mm, ok := m.Models[key]; ok && !mm.Translate {
			return "best"
		}
	}
	return key
}

// Run does the whole job for one file.
func (r *Runner) Run(ctx context.Context, path string, s Settings, emit func(Event)) (*Result, error) {
	if emit == nil {
		emit = func(Event) {}
	}
	if _, err := os.Stat(path); err != nil {
		return nil, userr.New(err, "Cannot read "+path, "Check the name and the folder.")
	}
	base := outBase(path, s.OutDir)
	if s.OutDir != "" {
		if err := os.MkdirAll(s.OutDir, 0o755); err != nil {
			return nil, userr.New(err, "Cannot create the folder "+s.OutDir, "Check the setting of the output folder.")
		}
	}
	if !s.Force {
		if done := existing(base); len(done) > 0 {
			return &Result{Subtitles: done, Skipped: true}, nil
		}
	}
	tools, eng, model, err := r.prepare(ctx, s, emit)
	if err != nil {
		return nil, err
	}
	info, err := media.Probe(ctx, tools, path)
	if err != nil {
		return nil, err
	}
	audio := info.Audio()
	if len(audio) == 0 {
		return nil, userr.New(nil, path+" has no sound", "There is nothing to subtitle in it.")
	}
	var vad string
	if s.Silence {
		if vad, err = r.RT.ModelPath(ctx, runtime.VADModel); err != nil {
			return nil, err
		}
	}
	work, done, err := r.workDir()
	if err != nil {
		return nil, err
	}
	defer done()

	// Which tracks, in which language.
	type pick struct {
		ordinal int
		lang    string
	}
	var picks []pick
	if len(s.Tracks) > 0 {
		for _, o := range s.Tracks {
			if o < 0 || o >= len(audio) {
				return nil, userr.New(nil, fmt.Sprintf("%s has no audio track %d", filepath.Base(path), o+1),
					fmt.Sprintf("It has %d audio track(s).", len(audio)))
			}
			picks = append(picks, pick{ordinal: o, lang: lang.Code(s.Language)})
		}
	}
	if len(picks) == 0 || s.Language == "" {
		var tracks []media.Track
		for i, st := range audio {
			if len(s.Tracks) > 0 && !containsInt(s.Tracks, i) {
				continue
			}
			t := media.Track{Ordinal: i, Stream: st, Lang: st.Lang()}
			if s.Language != "" {
				t.Lang = lang.Code(s.Language)
			} else {
				emit(Event{Stage: StageDetect, Track: i + 1, Tracks: len(audio), Percent: float64(i) * 100 / float64(len(audio)),
					Text: fmt.Sprintf("Listening to track %d of %d", i+1, len(audio))})
				if g, err := r.detect(ctx, tools, eng, model, info, st, i, s.Channel, work); err != nil {
					if ctx.Err() != nil {
						return nil, ctx.Err()
					}
					r.Log.Warn("language detection failed", "file", path, "track", i+1, "err", err)
				} else if g.Lang != "" {
					if t.Lang != "" && t.Lang != g.Lang {
						r.Log.Info("language tag and speech differ, the speech wins", "file", path, "track", i+1, "tag", t.Lang, "heard", g.Lang, "sure", g.Sure)
					}
					t.Lang = g.Lang
				}
			}
			tracks = append(tracks, t)
		}
		chosen := map[int]bool{}
		if len(s.Tracks) > 0 {
			for _, o := range s.Tracks {
				chosen[o] = true
			}
		} else {
			for _, o := range media.BestPerLanguage(tracks) {
				chosen[o] = true
			}
		}
		picks = nil
		for _, t := range tracks {
			if chosen[t.Ordinal] {
				picks = append(picks, pick{ordinal: t.Ordinal, lang: t.Lang})
			}
		}
	}

	res := &Result{}
	var subs []media.Subtitle
	used := map[string]int{}
	for n, p := range picks {
		st := audio[p.ordinal]
		emit(Event{Stage: StageExtract, Track: n + 1, Tracks: len(picks), Text: fmt.Sprintf("Reading the sound of track %d", p.ordinal+1)})
		raw := filepath.Join(work, fmt.Sprintf("track-%d.f32", p.ordinal))
		err := media.ExtractRaw(ctx, tools, path, st, p.ordinal, s.Channel, 0, 0, raw, func(sec float64) {
			if info.Duration > 0 {
				emit(Event{Stage: StageExtract, Track: n + 1, Tracks: len(picks), Percent: min(100, sec*100/info.Duration), Text: fmt.Sprintf("Reading the sound of track %d", p.ordinal+1)})
			}
		})
		if err != nil {
			return nil, err
		}
		emit(Event{Stage: StageTranscribe, Track: n + 1, Tracks: len(picks), Text: transcribeText(p.ordinal, p.lang)})
		out, err := eng.Transcribe(ctx, raw, engine.Options{
			Model: model, Language: p.lang, Translate: s.Translate, VADModel: vad,
			VADThreshold: s.VADThreshold, VADPadMS: s.VADPadMS, Beam: s.Beam, Prompt: s.Prompt,
		}, func(pc int) {
			emit(Event{Stage: StageTranscribe, Track: n + 1, Tracks: len(picks), Percent: float64(pc), Text: transcribeText(p.ordinal, p.lang)})
		})
		_ = os.Remove(raw) // ignore: the work folder goes at the end anyway; this frees the space early
		if err != nil {
			return nil, err
		}
		outLang := p.lang
		if outLang == "" {
			outLang = out.Language
		}
		if s.Translate {
			outLang = "en"
		}
		cues := s.Cleaner.Filter(subtitle.Build(out, s.Layout))
		if len(cues) == 0 {
			res.Notes = append(res.Notes, fmt.Sprintf("Track %d: no speech found, no subtitles", p.ordinal+1))
			continue
		}
		tag := outLang
		if tag == "" {
			tag = "und"
		}
		used[tag]++
		name := base + "." + tag
		if used[tag] > 1 {
			name += "." + strconv.Itoa(used[tag])
		}
		srt := name + ".srt"
		if err := writeAtomic(srt, []byte(subtitle.Render(cues))); err != nil {
			return nil, userr.New(err, "Cannot write "+srt, "Check the free space and that the program may write there.")
		}
		res.Subtitles = append(res.Subtitles, srt)
		title := lang.Name(outLang, false)
		if s.Translate {
			title += " (translated)"
		}
		subs = append(subs, media.Subtitle{Path: srt, Lang: outLang, Title: title + " (SuperSubtitler-v2)", Default: n == 0})
	}

	if info.HasVideo() && !s.SRTOnly && len(subs) > 0 {
		emit(Event{Stage: StageWrite, Text: "Writing the video with the subtitles"})
		mp4 := s.MP4
		if mp4 {
			if why := media.MP4Problems(info.Streams); len(why) > 0 {
				mp4 = false
				res.Notes = append(res.Notes, media.ContainerNote(why))
			}
		}
		ext := ".subbed.mkv"
		if mp4 {
			ext = ".subbed.mp4"
		}
		video := base + ext
		if err := media.Mux(ctx, tools, info, subs, mp4, video); err != nil {
			return res, err
		}
		res.Video = video
	}
	emit(Event{Stage: StageDone, Percent: 100, Text: "Done"})
	return res, nil
}

func transcribeText(ordinal int, l string) string {
	if l == "" {
		return fmt.Sprintf("Writing down what is said on track %d", ordinal+1)
	}
	return fmt.Sprintf("Writing down what is said on track %d (%s)", ordinal+1, lang.Name(l, false))
}

// outBase is the path of the results without their endings.
func outBase(path, outDir string) string {
	base := strings.TrimSuffix(path, filepath.Ext(path))
	if outDir != "" {
		base = filepath.Join(outDir, filepath.Base(base))
	}
	return base
}

// existing lists results of an earlier run: BASE.xx.srt.
func existing(base string) []string {
	matches, _ := filepath.Glob(globEscape(base) + ".*.srt") // ignore: a bad pattern means none
	return matches
}

func globEscape(s string) string {
	r := strings.NewReplacer("*", `\*`, "?", `\?`, "[", `\[`)
	if os.PathSeparator == '\\' {
		// No escaping on Windows; brackets match themselves often enough.
		return s
	}
	return r.Replace(s)
}

func containsInt(list []int, v int) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func (r *Runner) workDir() (string, func(), error) {
	if err := os.MkdirAll(r.WorkDir, 0o755); err != nil {
		return "", nil, userr.New(err, "Cannot create the work folder "+r.WorkDir, "Check the free space and that the program may write there.")
	}
	dir, err := os.MkdirTemp(r.WorkDir, "job-")
	if err != nil {
		return "", nil, userr.New(err, "Cannot create the work folder "+r.WorkDir, "Check the free space.")
	}
	return dir, func() { _ = os.RemoveAll(dir) }, nil // ignore: emptied at the next start
}

func concat(parts []string, out string) error {
	f, err := os.Create(out)
	if err != nil {
		return err
	}
	for _, p := range parts {
		data, err := os.ReadFile(p)
		if err != nil {
			f.Close() // ignore: the error above counts
			return err
		}
		if _, err := f.Write(data); err != nil {
			f.Close() // ignore: the error above counts
			return err
		}
	}
	return f.Close()
}

func writeAtomic(path string, data []byte) error {
	tmp := path + ".part"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// logWriter sends the engine's messages to the log, line by line.
type logWriter struct{ l *slog.Logger }

func (w logWriter) Write(p []byte) (int, error) {
	if w.l != nil {
		w.l.Debug("engine", "line", strings.TrimRight(string(p), "\n"))
	}
	return len(p), nil
}
