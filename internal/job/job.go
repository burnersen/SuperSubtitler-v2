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
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/burnersen/SuperSubtitler-v2/internal/engine"
	"github.com/burnersen/SuperSubtitler-v2/internal/lang"
	"github.com/burnersen/SuperSubtitler-v2/internal/media"
	"github.com/burnersen/SuperSubtitler-v2/internal/runtime"
	"github.com/burnersen/SuperSubtitler-v2/internal/subtitle"
	"github.com/burnersen/SuperSubtitler-v2/internal/userr"
)

// Settings of one run.
type Settings struct {
	Model        string     // runtime model key or own file
	Language     string     // forced source language; "" detect
	Translate    bool       // subtitles in English (Whisper's own translation)
	TranslateTo  []string   // also subtitles in these languages (MADLAD-400), codes like "de"
	FromSubtitle string     // translate these subtitles instead of hearing the sound: "#2" (2nd subtitle track) or an .srt file
	Tracks       []int      // audio ordinals; nil: the best of every language
	Channel      int        // a single physical channel; -1 the usual mix
	MP4          bool       // MP4 instead of MKV
	SRTOnly      bool       // no video file
	Keep         media.Keep // which subtitle tracks the video gets
	OutDir       string     // "" next to the source
	Force        bool       // do it again even when the results are there
	Silence      bool       // the silence filter
	Other        bool       // parts in another language: written down in it and translated into the track's language
	VADThreshold float64
	VADPadMS     int
	Beam         int
	Prompt       string
	Layout       subtitle.Layout
	Cleaner      subtitle.Cleaner
}

// ForMusic sets s up for music and concerts: the silence filter does not
// hear singing, so the whole sound is heard; sung words are drawn out with
// long pauses between them, which must not split every word into its own
// subtitle.
func (s *Settings) ForMusic() {
	s.Silence = false
	s.Layout.GapSplitMs = max(s.Layout.GapSplitMs, 2000)
}

// Stage of a job, for progress and the web page.
type Stage string

// The stages in order.
const (
	StagePrepare    Stage = "prepare" // downloading engine, FFmpeg, models
	StageDetect     Stage = "detect"  // finding the languages
	StageExtract    Stage = "extract" // reading the sound of a track
	StageTranscribe Stage = "transcribe"
	StageTranslate  Stage = "translate" // subtitles into other languages
	StageWrite      Stage = "write"     // subtitles and video
	StageDone       Stage = "done"
)

// Event tells how far a job is.
type Event struct {
	Stage   Stage
	Track   int     // 1-based track being worked on, 0 for the file
	Tracks  int     // how many tracks this file gets subtitles for
	Percent float64 // of the stage, 0..100
	Text    string  // for people, English
	Audio   int     // 1-based number of the audio track in the file, 0 for none
	Lang    string  // language being written down, "" for none
}

// Result of a job.
type Result struct {
	Subtitles []string // .srt files written
	Texts     []string // .txt files with the plain text (recordings without a picture)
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
	VideoExt = []string{".mkv", ".mp4", ".mov", ".m4v", ".avi", ".ts", ".m2ts", ".mts", ".webm", ".mpg", ".mpeg", ".wmv", ".flv", ".3gp", ".3g2", ".vob",
		".ogv", ".asf", ".divx", ".f4v", ".rm", ".rmvb", ".mxf", ".dv", ".m2v", ".mod", ".tod"}
	AudioExt = []string{".m4a", ".mp3", ".wav", ".flac", ".aac", ".ogg", ".opus", ".m4b", ".wma", ".mka",
		".aif", ".aiff", ".aifc", ".caf", ".amr", ".awb", ".3ga", ".m4r", ".oga", ".spx", ".weba", ".wv", ".ape", ".mpc", ".tta",
		".ac3", ".eac3", ".dts", ".mp2", ".mpa", ".au", ".snd", ".voc", ".w64", ".rf64", ".qcp", ".gsm", ".ra", ".dss"}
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

// IsAudio says whether path is a sound file by its name (a recording).
func IsAudio(path string) bool {
	return slices.Contains(AudioExt, strings.ToLower(filepath.Ext(path)))
}

// IsResult tells a video this program wrote (name.subbed.ext): it is
// never worked on again, but the folder browser shows it greyed out, so
// a folder full of them does not look empty.
func IsResult(path string) bool {
	base := strings.ToLower(filepath.Base(path))
	if !strings.Contains(base, ".subbed.") || strings.HasPrefix(base, ".") {
		return false
	}
	ext := strings.ToLower(filepath.Ext(path))
	return slices.Contains(VideoExt, ext) || slices.Contains(AudioExt, ext)
}

// TrackInfo describes one audio track for a choice on the page.
type TrackInfo struct {
	Ordinal   int     `json:"ordinal"` // 1-based, as -track: counts
	Label     string  `json:"label"`
	LabelDE   string  `json:"labelDe"`
	Tag       string  `json:"tag"`       // language of the file's tag
	Detected  string  `json:"detected"`  // language the engine heard
	Sure      float64 `json:"sure"`      // 0..1
	Side      bool    `json:"side"`      // commentary, audio description
	Suggested bool    `json:"suggested"` // picked by default
	Channel   int     `json:"channel"`   // 1-based channel that carries the speech; 0 the usual mix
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
		t := media.Track{Ordinal: i, Stream: st, Lang: st.Lang(), Channel: s.Channel}
		if s.Language != "" {
			t.Lang = lang.Code(s.Language)
		} else if g, ch, err := r.listen(ctx, tools, eng, model, info, st, i, s.Channel, work); err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			r.Log.Warn("language detection failed", "file", path, "track", i+1, "err", err)
		} else if g.Lang != "" {
			t.Lang, t.Sure, t.Channel = g.Lang, g.Sure, ch
		}
		tracks = append(tracks, t)
	}
	suggested := map[int]bool{}
	for _, o := range media.BestPerLanguage(tracks) {
		suggested[o] = true
	}
	for _, t := range tracks {
		plan.Tracks = append(plan.Tracks, TrackInfo{
			Ordinal: t.Ordinal + 1, Label: t.Stream.Label(false), LabelDE: t.Stream.Label(true),
			Tag: t.Stream.Lang(), Detected: t.Lang, Sure: t.Sure, Side: t.Stream.SideTrack(), Suggested: suggested[t.Ordinal], Channel: t.Channel + 1,
		})
	}
	return plan, nil
}

// Checking the channels one by one: only when the usual mix leaves the
// engine unsure, and only when a single channel is clearly better.
const (
	unsureBelow   = 0.8
	clearlyBetter = 0.15
	maxChannels   = 8
	sureEnough    = 0.95
)

// listen finds the language of a track. A track with three or more
// channels where the usual mix (the centre, where films put the voices)
// leaves the engine unsure is heard channel by channel too: when the
// channels were mixed up and the voices are elsewhere, that channel is
// used. The channel is -1 for the usual mix.
func (r *Runner) listen(ctx context.Context, tools media.Tools, eng *engine.Engine, model string, info *media.Info, st media.Stream, ordinal, channel int, work string) (engine.Guess, int, error) {
	g, err := r.detect(ctx, tools, eng, model, info, st, ordinal, channel, work)
	r.Log.Info("track heard", "file", info.Path, "track", ordinal+1, "lang", g.Lang, "sure", g.Sure)
	if err != nil || channel >= 0 || st.Channels < 3 || g.Sure >= unsureBelow {
		return g, channel, err
	}
	best, bestCh := g, -1
	for k := 0; k < min(st.Channels, maxChannels); k++ {
		if k == 3 && st.HasLFE() {
			continue // the bass channel carries no voices
		}
		gk, err := r.detect(ctx, tools, eng, model, info, st, ordinal, k, work)
		if err != nil {
			if ctx.Err() != nil {
				return g, -1, ctx.Err()
			}
			continue
		}
		if gk.Sure > best.Sure {
			best, bestCh = gk, k
		}
		if best.Sure >= sureEnough && best.Sure >= g.Sure+clearlyBetter {
			break // found; the other channels need not be heard
		}
	}
	if bestCh >= 0 && best.Sure >= g.Sure+clearlyBetter {
		r.Log.Info("the voices are on another channel", "file", info.Path, "track", ordinal+1, "channel", bestCh+1, "sure", best.Sure, "mix", g.Sure)
		return best, bestCh, nil
	}
	return g, -1, nil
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
	if s.FromSubtitle != "" {
		// Translating what is there: an earlier result does not count.
		return r.fromSubtitle(ctx, path, base, s, emit)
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
		channel int // -1 the usual mix
	}
	var picks []pick
	if len(s.Tracks) > 0 {
		for _, o := range s.Tracks {
			if o < 0 || o >= len(audio) {
				return nil, userr.New(nil, fmt.Sprintf("%s has no audio track %d", filepath.Base(path), o+1),
					fmt.Sprintf("It has %d audio track(s).", len(audio)))
			}
			picks = append(picks, pick{ordinal: o, lang: lang.Code(s.Language), channel: s.Channel})
		}
	}
	if len(picks) == 0 || s.Language == "" {
		var tracks []media.Track
		for i, st := range audio {
			if len(s.Tracks) > 0 && !containsInt(s.Tracks, i) {
				continue
			}
			t := media.Track{Ordinal: i, Stream: st, Lang: st.Lang(), Channel: s.Channel}
			if s.Language != "" {
				t.Lang = lang.Code(s.Language)
			} else {
				emit(Event{Stage: StageDetect, Track: i + 1, Tracks: len(audio), Percent: float64(i) * 100 / float64(len(audio)),
					Text: fmt.Sprintf("Listening to track %d of %d", i+1, len(audio))})
				if g, ch, err := r.listen(ctx, tools, eng, model, info, st, i, s.Channel, work); err != nil {
					if ctx.Err() != nil {
						return nil, ctx.Err()
					}
					r.Log.Warn("language detection failed", "file", path, "track", i+1, "err", err)
				} else if g.Lang != "" {
					if t.Lang != "" && t.Lang != g.Lang {
						r.Log.Info("language tag and speech differ, the speech wins", "file", path, "track", i+1, "tag", t.Lang, "heard", g.Lang, "sure", g.Sure)
					}
					t.Lang, t.Channel = g.Lang, ch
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
				picks = append(picks, pick{ordinal: t.Ordinal, lang: t.Lang, channel: t.Channel})
			}
		}
	}

	res := &Result{}
	var subs []media.Subtitle
	used := map[string]int{}
	var made []madeTrack // for the translations
	for n, p := range picks {
		st := audio[p.ordinal]
		emit(Event{Stage: StageExtract, Track: n + 1, Tracks: len(picks), Audio: p.ordinal + 1, Text: fmt.Sprintf("Reading the sound of track %d", p.ordinal+1)})
		raw := filepath.Join(work, fmt.Sprintf("track-%d.f32", p.ordinal))
		err := media.ExtractRaw(ctx, tools, path, st, p.ordinal, p.channel, 0, 0, raw, func(sec float64) {
			if info.Duration > 0 {
				emit(Event{Stage: StageExtract, Track: n + 1, Tracks: len(picks), Audio: p.ordinal + 1, Percent: min(100, sec*100/info.Duration), Text: fmt.Sprintf("Reading the sound of track %d", p.ordinal+1)})
			}
		})
		if err != nil {
			return nil, err
		}
		emit(Event{Stage: StageTranscribe, Track: n + 1, Tracks: len(picks), Audio: p.ordinal + 1, Lang: p.lang, Text: transcribeText(p.ordinal, p.lang)})
		prompt := promptFor(s.Prompt, p.lang, s.Translate)
		out, err := eng.Transcribe(ctx, raw, engine.Options{
			Model: model, Language: p.lang, Translate: s.Translate, VADModel: vad,
			VADThreshold: s.VADThreshold, VADPadMS: s.VADPadMS, Beam: s.Beam, Prompt: prompt, Other: s.Other,
			DTW: engine.DTWPreset(model),
		}, func(pc int) {
			emit(Event{Stage: StageTranscribe, Track: n + 1, Tracks: len(picks), Audio: p.ordinal + 1, Lang: p.lang, Percent: float64(pc), Text: transcribeText(p.ordinal, p.lang)})
		})
		_ = os.Remove(raw) // ignore: the work folder goes at the end anyway; this frees the space early
		if err != nil {
			return nil, err
		}
		out.Segments = dropPromptEcho(out.Segments, prompt)
		outLang := p.lang
		if outLang == "" {
			outLang = out.Language
		}
		if s.Translate {
			outLang = "en"
		}
		cues := s.Cleaner.Filter(subtitle.Build(out, s.Layout))
		var heard map[string][]subtitle.Cue
		if s.Other && !s.Translate && outLang != "" {
			var note string
			if cues, heard, note, err = r.translateOther(ctx, s, out, cues, outLang, emit); err != nil {
				return nil, err
			}
			if note != "" {
				res.Notes = append(res.Notes, fmt.Sprintf("Track %d: %s", p.ordinal+1, note))
			}
		}
		if len(cues) == 0 {
			res.Notes = append(res.Notes, fmt.Sprintf("Track %d: no speech found, no subtitles", p.ordinal+1))
			continue
		}
		tag := outLang
		if tag == "" {
			tag = "und"
		}
		srt, err := writeSubtitle(base, tag, used, cues)
		if err != nil {
			return nil, err
		}
		res.Subtitles = append(res.Subtitles, srt)
		if err := res.addText(srt, cues, !info.HasVideo()); err != nil {
			return nil, err
		}
		title := lang.Name(outLang, false)
		if s.Translate {
			title += " (translated)"
		}
		subs = append(subs, media.Subtitle{Path: srt, Lang: outLang, Title: title + " (SuperSubtitler-v2)", Default: n == 0})
		made = append(made, madeTrack{lang: outLang, cues: cues, heard: heard})
	}

	if len(s.TranslateTo) > 0 && len(made) > 0 {
		more, err := r.translate(ctx, s, made, emit)
		if err != nil {
			return nil, err
		}
		for _, t := range more {
			srt, err := writeSubtitle(base, t.lang, used, t.cues)
			if err != nil {
				return nil, err
			}
			res.Subtitles = append(res.Subtitles, srt)
			if err := res.addText(srt, t.cues, !info.HasVideo()); err != nil {
				return nil, err
			}
			subs = append(subs, media.Subtitle{Path: srt, Lang: t.lang, Title: lang.Name(t.lang, false) + " (translated, SuperSubtitler-v2)"})
		}
		if len(more) > 0 && len(subs) > len(more) {
			// The translation is what the user asked for: it is shown first.
			for i := range subs {
				subs[i].Default = i == len(subs)-len(more)
			}
		}
	}

	if info.HasVideo() && !s.SRTOnly && len(s.Keep.Subs(subs)) > 0 {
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
		if err := media.Mux(ctx, tools, info, subs, s.Keep, mp4, video); err != nil {
			return res, err
		}
		res.Video = video
	}
	emit(Event{Stage: StageDone, Percent: 100, Text: "Done"})
	return res, nil
}

// fromSubtitle translates subtitles that are there already (a text track
// of the video or an .srt file) into s.TranslateTo, with their times as
// they are: no sound is heard.
func (r *Runner) fromSubtitle(ctx context.Context, path, base string, s Settings, emit func(Event)) (*Result, error) {
	if len(s.TranslateTo) == 0 {
		return nil, userr.New(nil, "No language to translate the subtitles into",
			"Fill in \"Also subtitles in\" (like de or de,fr), or the setting translateTo.")
	}
	emit(Event{Stage: StagePrepare, Text: "Getting FFmpeg ready"})
	ff, fp, err := r.RT.FFmpeg(ctx)
	if err != nil {
		return nil, err
	}
	tools := media.Tools{FFmpeg: ff, FFprobe: fp}
	info, err := media.Probe(ctx, tools, path)
	if err != nil {
		return nil, err
	}
	src, srcLang := s.FromSubtitle, ""
	if n, ok := strings.CutPrefix(s.FromSubtitle, "#"); ok {
		k, err := strconv.Atoi(n)
		subs := info.Subtitles()
		if err != nil || k < 1 || k > len(subs) {
			return nil, userr.New(err, fmt.Sprintf("%s has no subtitle track %s", filepath.Base(path), n),
				fmt.Sprintf("It has %d subtitle track(s).", len(subs)))
		}
		if !subs[k-1].Text {
			return nil, userr.New(nil, fmt.Sprintf("Subtitle track %d of %s is made of pictures (%s)", k, filepath.Base(path), subs[k-1].Codec),
				"Only subtitles made of text can be translated. Choose another track, or let the sound be heard.")
		}
		work, done, err := r.workDir()
		if err != nil {
			return nil, err
		}
		defer done()
		src, srcLang = filepath.Join(work, "source.srt"), subs[k-1].Lang
		emit(Event{Stage: StagePrepare, Text: fmt.Sprintf("Reading subtitle track %d", k)})
		if err := media.ExtractSubtitle(ctx, tools, path, k, src); err != nil {
			return nil, err
		}
	} else {
		if _, err := os.Stat(src); err != nil && !filepath.IsAbs(src) {
			src = filepath.Join(filepath.Dir(path), src) // a name next to the video
		}
		srcLang = SRTLang(src)
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return nil, userr.New(err, "Cannot read the subtitles "+src, "Check the name and the folder.")
	}
	cues := subtitle.ParseSRT(string(data))
	if len(cues) == 0 {
		return nil, userr.New(nil, "No subtitles found in "+filepath.Base(src), "Is it an SRT file with text?")
	}
	r.Log.Info("translating existing subtitles", "file", path, "from", s.FromSubtitle, "lang", srcLang, "cues", len(cues))
	s.Layout.KeepTimes = true
	more, err := r.translate(ctx, s, []madeTrack{{lang: srcLang, cues: cues}}, emit)
	if err != nil {
		return nil, err
	}
	res := &Result{}
	used := map[string]int{}
	var subs []media.Subtitle
	for i, t := range more {
		srt, err := writeSubtitle(base, t.lang, used, t.cues)
		if err != nil {
			return nil, err
		}
		res.Subtitles = append(res.Subtitles, srt)
		subs = append(subs, media.Subtitle{Path: srt, Lang: t.lang, Title: lang.Name(t.lang, false) + " (translated, SuperSubtitler-v2)", Default: i == 0})
	}
	if len(more) == 0 {
		res.Notes = append(res.Notes, "The subtitles are in the wanted language already; nothing to translate")
	}
	if info.HasVideo() && !s.SRTOnly && len(s.Keep.Subs(subs)) > 0 {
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
		if err := media.Mux(ctx, tools, info, subs, s.Keep, mp4, video); err != nil {
			return res, err
		}
		res.Video = video
	}
	emit(Event{Stage: StageDone, Percent: 100, Text: "Done"})
	return res, nil
}

// SRTLang guesses the language of an .srt file from its name: film.de.srt.
func SRTLang(path string) string {
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	if i := strings.LastIndex(name, "."); i >= 0 {
		return lang.Code(name[i+1:])
	}
	return ""
}

// madeTrack is the subtitles of one language.
type madeTrack struct {
	lang  string
	cues  []subtitle.Cue
	heard map[string][]subtitle.Cue // parts in other languages as they were heard, by language
}

// addText writes the plain text of a recording next to its subtitles
// (name.de.txt beside name.de.srt), when want: a recording is read, not
// watched.
func (res *Result) addText(srt string, cues []subtitle.Cue, want bool) error {
	if !want {
		return nil
	}
	txt := strings.TrimSuffix(srt, ".srt") + ".txt"
	if err := writeAtomic(txt, []byte(subtitle.Text(cues))); err != nil {
		return userr.New(err, "Cannot write "+txt, "Check the free space and that the program may write there.")
	}
	res.Texts = append(res.Texts, txt)
	return nil
}

// writeSubtitle writes BASE.tag.srt (BASE.tag.2.srt for a second one).
func writeSubtitle(base, tag string, used map[string]int, cues []subtitle.Cue) (string, error) {
	used[tag]++
	name := base + "." + tag
	if used[tag] > 1 {
		name += "." + strconv.Itoa(used[tag])
	}
	srt := name + ".srt"
	if err := writeAtomic(srt, []byte(subtitle.Render(cues))); err != nil {
		return "", userr.New(err, "Cannot write "+srt, "Check the free space and that the program may write there.")
	}
	return srt, nil
}

// translate makes the subtitles of every language of s.TranslateTo that is
// not spoken in the file already, from one of the made tracks: English
// when there is one (the model translates from English best), else the
// first.
func (r *Runner) translate(ctx context.Context, s Settings, made []madeTrack, emit func(Event)) ([]madeTrack, error) {
	have := map[string]bool{}
	src := made[0]
	for _, m := range made {
		have[m.lang] = true
		if m.lang == "en" && src.lang != "en" {
			src = m
		}
	}
	var targets []string
	for _, to := range s.TranslateTo {
		if to = lang.Code(to); to != "" && !have[to] && !slices.Contains(targets, to) {
			targets = append(targets, to)
		}
	}
	if len(targets) == 0 {
		return nil, nil
	}
	emit(Event{Stage: StagePrepare, Text: "Getting the translator ready"})
	exe, model, err := r.RT.Translator(ctx)
	if err != nil {
		return nil, err
	}
	tr := &engine.Translator{Path: exe, Model: model, Threads: r.Threads, NoGPU: r.NoGPU, Log: logWriter{r.Log}}
	units := subtitle.Units(src.cues)
	texts := make([]string, len(units))
	for i, u := range units {
		texts[i] = u.Text
	}
	var out []madeTrack
	for k, to := range targets {
		text := fmt.Sprintf("Translating the subtitles into %s", lang.Name(to, false))
		emit(Event{Stage: StageTranslate, Track: k + 1, Tracks: len(targets), Lang: to, Text: text})
		lines, err := tr.Translate(ctx, to, texts, func(done int) {
			emit(Event{Stage: StageTranslate, Track: k + 1, Tracks: len(targets), Lang: to, Percent: float64(done) * 100 / float64(len(texts)), Text: text})
		})
		if err != nil {
			return nil, err
		}
		r.Log.Info("translated", "from", src.lang, "to", to, "units", len(units))
		apply := subtitle.ApplyTranslations
		if s.Layout.KeepTimes {
			apply = subtitle.ApplyTranslationsKeepTimes
		}
		cues := apply(src.cues, units, lines, s.Layout)
		if h := src.heard[to]; len(h) > 0 {
			// A part that was in this language is taken as it was heard,
			// not translated there and back (a German song in an English film).
			cues = subtitle.Merge(subtitle.Without(cues, h), h, s.Layout)
		}
		out = append(out, madeTrack{lang: to, cues: cues})
	}
	return out, nil
}

// translateOther translates the parts in another language than the
// track's (an English song in a German film) into the track's language,
// with their times. Sung words come with long pauses, so these parts are
// laid out as in the music mode. Without the translator they stay as they
// were heard, and note says so.
func (r *Runner) translateOther(ctx context.Context, s Settings, out *engine.Result, cues []subtitle.Cue, to string, emit func(Event)) (_ []subtitle.Cue, heard map[string][]subtitle.Cue, note string, _ error) {
	own := *out
	own.Segments = nil
	others := map[string]*engine.Result{}
	from := ""
	for _, seg := range out.Segments {
		if seg.Lang == "" || seg.Lang == to {
			own.Segments = append(own.Segments, seg)
			continue
		}
		if others[seg.Lang] == nil {
			o := *out
			o.Segments = nil
			others[seg.Lang] = &o
		}
		others[seg.Lang].Segments = append(others[seg.Lang].Segments, seg)
		from = seg.Lang
	}
	if len(others) == 0 {
		return cues, nil, "", nil
	}
	music := s
	music.ForMusic()
	heard = map[string][]subtitle.Cue{}
	var part []subtitle.Cue
	for l, o := range others {
		heard[l] = s.Cleaner.Filter(subtitle.Build(o, music.Layout))
		part = subtitle.Merge(part, heard[l], s.Layout)
	}
	if len(part) == 0 {
		return cues, nil, "", nil
	}
	if len(others) > 1 {
		from = "other languages"
	} else {
		from = lang.Name(from, false)
	}
	cues = s.Cleaner.Filter(subtitle.Build(&own, s.Layout))
	text := fmt.Sprintf("Translating the parts in %s into %s", from, lang.Name(to, false))
	emit(Event{Stage: StageTranslate, Lang: to, Text: text})
	exe, model, err := r.RT.Translator(ctx)
	if err == nil {
		tr := &engine.Translator{Path: exe, Model: model, Threads: r.Threads, NoGPU: r.NoGPU, Log: logWriter{r.Log}}
		units := subtitle.Units(part)
		texts := make([]string, len(units))
		for i, u := range units {
			texts[i] = u.Text
		}
		var lines []string
		if lines, err = tr.Translate(ctx, to, texts, func(done int) {
			emit(Event{Stage: StageTranslate, Lang: to, Percent: float64(done) * 100 / float64(len(texts)), Text: text})
		}); err == nil {
			r.Log.Info("translated parts in another language", "from", from, "to", to, "subtitles", len(part))
			part = subtitle.ApplyTranslationsKeepTimes(part, units, lines, s.Layout)
		}
	}
	if err != nil {
		if ctx.Err() != nil {
			return nil, nil, "", ctx.Err()
		}
		r.Log.Warn("parts in another language are not translated", "err", err)
		note = fmt.Sprintf("%d subtitles in %s are not translated (%v)", len(part), from, err)
	}
	return subtitle.Merge(cues, part, s.Layout), heard, note, nil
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

// HasResults tells whether path has subtitles of an earlier run (in outDir,
// or next to it when outDir is empty).
func HasResults(path, outDir string) bool { return len(existing(outBase(path, outDir))) > 0 }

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

// startPrompts are short sentences with punctuation. Given to the engine as
// the text "before" the film, they keep it writing sentences with commas
// and full stops: without them, whisper.cpp with large-v3-turbo sometimes
// writes long stretches without any punctuation, and the subtitles cannot
// be split at sentences any more (SuperSubtitler-v2 0.1.3).
var startPrompts = map[string]string{
	"en": "Hello, welcome. How are you? I'm fine, thanks.",
	"de": "Hallo, willkommen. Wie geht es dir? Gut, danke.",
	"fr": "Bonjour, bienvenue. Comment allez-vous ? Très bien, merci.",
	"es": "Hola, bienvenidos. ¿Cómo estás? Muy bien, gracias.",
	"it": "Ciao, benvenuti. Come stai? Bene, grazie.",
	"nl": "Hallo, welkom. Hoe gaat het? Goed, dank je.",
	"pt": "Olá, bem-vindos. Como vai? Bem, obrigado.",
	"pl": "Cześć, witamy. Jak się masz? Dobrze, dziękuję.",
}

// promptFor is the user's prompt, or else the start sentence of the
// language that is written down.
// dropPromptEcho removes what the model only repeated from the start
// prompt: in music before the first words it may write the prompt's last
// sentence ("I'm fine, thanks.") although nobody says it. Such an echo is
// the end of the prompt, word for word, and the model is unsure of it;
// the same words really spoken come with high certainty.
func dropPromptEcho(segs []engine.Segment, prompt string) []engine.Segment {
	p := plainWords(prompt)
	if p == "" {
		return segs
	}
	return slices.DeleteFunc(segs, func(seg engine.Segment) bool {
		t := plainWords(seg.Text)
		if t == "" || (t != p && !strings.HasSuffix(p, " "+t)) || len(seg.Tokens) == 0 {
			return false
		}
		sum := 0.0
		for _, tok := range seg.Tokens {
			sum += tok.P
		}
		return sum/float64(len(seg.Tokens)) < 0.8
	})
}

// plainWords: lower case words without punctuation, one space between.
func plainWords(s string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '\''
	}), " ")
}

func promptFor(user, language string, translate bool) string {
	if user != "" {
		return user
	}
	if translate {
		return startPrompts["en"]
	}
	return startPrompts[language]
}
