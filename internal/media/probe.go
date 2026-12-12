// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

// Package media does the audio and video work with FFmpeg: what a file
// holds (Probe), the sound of one track for the engine (ExtractWAV), and
// the finished video with the new subtitles (Mux).
package media

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/burnersen/SuperSubtitler-v2/internal/lang"
	"github.com/burnersen/SuperSubtitler-v2/internal/proc"
	"github.com/burnersen/SuperSubtitler-v2/internal/userr"
)

// Tools are the paths of ffmpeg and ffprobe.
type Tools struct {
	FFmpeg, FFprobe string
}

// Stream is one stream as ffprobe reports it.
type Stream struct {
	Index         int               `json:"index"`
	CodecType     string            `json:"codec_type"`
	CodecName     string            `json:"codec_name"`
	Profile       string            `json:"profile"`
	Channels      int               `json:"channels"`
	ChannelLayout string            `json:"channel_layout"`
	BitRate       string            `json:"bit_rate"`
	Tags          map[string]string `json:"tags"`
	Disposition   map[string]int    `json:"disposition"`
}

// Info is what a file holds.
type Info struct {
	Path     string
	Streams  []Stream
	Duration float64 // seconds; 0 when unknown
	Format   string  // ffprobe's format_name, e.g. "matroska,webm"
}

// Probe asks ffprobe what path holds.
func Probe(ctx context.Context, t Tools, path string) (*Info, error) {
	var out, errOut bytes.Buffer
	err := proc.Run(ctx, proc.Options{Stdout: &out, Stderr: &errOut}, t.FFprobe,
		"-v", "error", "-show_streams", "-show_format", "-of", "json", path)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, userr.New(fmt.Errorf("%w: %s", err, strings.TrimSpace(errOut.String())),
			"Cannot read "+path, "Is it a video or audio file? Damaged or incomplete files cannot be read.")
	}
	return parseProbe(path, out.Bytes())
}

func parseProbe(path string, data []byte) (*Info, error) {
	var raw struct {
		Streams []Stream `json:"streams"`
		Format  struct {
			Duration   string `json:"duration"`
			FormatName string `json:"format_name"`
		} `json:"format"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, userr.New(err, "Cannot read "+path, "FFprobe gave no readable answer. Please report it with the log file.")
	}
	d, _ := strconv.ParseFloat(raw.Format.Duration, 64) // ignore: 0 means unknown
	return &Info{Path: path, Streams: raw.Streams, Duration: d, Format: raw.Format.FormatName}, nil
}

// Audio lists the audio streams; their position in this list is the
// ordinal FFmpeg's "0:a:N" means.
func (i *Info) Audio() []Stream {
	var out []Stream
	for _, s := range i.Streams {
		if s.CodecType == "audio" {
			out = append(out, s)
		}
	}
	return out
}

// HasVideo: a real picture (not only a cover).
func (i *Info) HasVideo() bool {
	for _, s := range i.Streams {
		if s.CodecType == "video" && s.Disposition["attached_pic"] != 1 {
			return true
		}
	}
	return false
}

// Lang is the language tag of a stream as the engine's code, "" without one.
func (s Stream) Lang() string { return lang.Code(s.Tags["language"]) }

// Title is the stream's own title, "" without one.
func (s Stream) Title() string { return s.Tags["title"] }

// Label describes an audio track for the user: "German, AC3 5.1, Director's comment".
func (s Stream) Label(german bool) string {
	var parts []string
	if l := s.Lang(); l != "" {
		parts = append(parts, lang.Name(l, german))
	}
	codec := strings.ToUpper(s.CodecName)
	if s.Profile != "" && strings.Contains(strings.ToLower(s.Profile), "ma") && s.CodecName == "dts" {
		codec = "DTS-HD MA"
	}
	switch {
	case s.ChannelLayout != "":
		codec += " " + strings.TrimSuffix(s.ChannelLayout, "(side)")
	case s.Channels > 0:
		codec += fmt.Sprintf(" %dch", s.Channels)
	}
	parts = append(parts, codec)
	if t := s.Title(); t != "" {
		parts = append(parts, t)
	}
	return strings.Join(parts, ", ")
}

// SideTrack: a commentary, an audio description or karaoke: never the one
// to subtitle the film by.
func (s Stream) SideTrack() bool {
	if s.Disposition["comment"] == 1 || s.Disposition["visual_impaired"] == 1 || s.Disposition["karaoke"] == 1 {
		return true
	}
	title := strings.ToLower(s.Title())
	for _, w := range []string{"comment", "kommentar", "commentaire", "commento", "comentario",
		"description", "deskription", "beschreibung", "hörfilm", "hoerfilm", "sehbehindert",
		"visually impaired", "audiodescri", "karaoke"} {
		if strings.Contains(title, w) {
			return true
		}
	}
	return false
}

// HasCentre: a surround mix with a centre channel, where the dialogue is.
func (s Stream) HasCentre() bool {
	if c, known := centreLayouts[s.ChannelLayout]; known {
		return c
	}
	// No or an unknown layout: FFmpeg's standard layouts for 3 and more
	// channels put the centre on the third channel, except quad (4).
	return s.Channels == 3 || s.Channels >= 5
}

// HasLFE: the fourth channel is the bass channel (x.1 layouts, and six or
// eight channels without a named layout).
func (s Stream) HasLFE() bool {
	if _, known := centreLayouts[s.ChannelLayout]; known {
		return strings.Contains(s.ChannelLayout, ".1") || s.ChannelLayout == "22.2"
	}
	return s.Channels == 6 || s.Channels == 8
}

// namedLayout tells whether FFmpeg knows the layout by name, so a filter
// can name its channels (FL, FR, FC) instead of counting them.
func (s Stream) namedLayout() bool {
	_, known := centreLayouts[s.ChannelLayout]
	return known
}

// centreLayouts are FFmpeg's channel layouts (ffmpeg -layouts) and whether
// they have a front centre channel, where films put the dialogue.
var centreLayouts = map[string]bool{
	"mono": false, "stereo": false, "2.1": false, "3.0": true, "3.0(back)": false, "4.0": true,
	"quad": false, "quad(side)": false, "3.1": true, "5.0": true, "5.0(side)": true, "4.1": true,
	"5.1": true, "5.1(side)": true, "6.0": true, "6.0(front)": false, "3.1.2": true, "hexagonal": true,
	"6.1": true, "6.1(back)": true, "6.1(front)": false, "7.0": true, "7.0(front)": true, "7.1": true,
	"7.1(wide)": true, "7.1(wide-side)": true, "5.1.2": true, "5.1.2(back)": true, "octagonal": true,
	"cube": false, "5.1.4": true, "7.1.2": true, "7.1.4": true, "7.2.3": true, "9.1.4": true,
	"9.1.6": true, "hexadecagonal": true, "binaural": false, "downmix": false, "22.2": true,
}

// Lossless: a lossless format (TrueHD, FLAC, PCM, DTS-HD MA).
func (s Stream) Lossless() bool {
	c := strings.ToLower(s.CodecName)
	return c == "truehd" || c == "flac" || c == "mlp" || strings.HasPrefix(c, "pcm_") ||
		(c == "dts" && strings.Contains(strings.ToLower(s.Profile), "ma"))
}

func (s Stream) bitRate() int {
	n, _ := strconv.Atoi(s.BitRate) // ignore: 0 when unknown
	return n
}

// textSubtitleCodecs are subtitle formats that hold text (and can be
// translated); pictures (PGS, DVD, DVB) cannot.
var textSubtitleCodecs = []string{"subrip", "srt", "ass", "ssa", "mov_text", "webvtt", "text"}

// SubtitleTrack is a subtitle stream of the file; N counts the subtitle
// streams from 1, as FFmpeg's "0:s:N-1".
type SubtitleTrack struct {
	N      int    `json:"n"`
	Lang   string `json:"lang"`
	Title  string `json:"title"`
	Codec  string `json:"codec"`
	Text   bool   `json:"text"`   // text, not pictures: it can be translated
	Forced bool   `json:"forced"` // only the foreign-language parts
}

// Subtitles lists the subtitle streams.
func (i *Info) Subtitles() []SubtitleTrack {
	var out []SubtitleTrack
	for _, s := range i.Streams {
		if s.CodecType != "subtitle" {
			continue
		}
		out = append(out, SubtitleTrack{
			N: len(out) + 1, Lang: s.Lang(), Title: s.Title(), Codec: s.CodecName,
			Text: slices.Contains(textSubtitleCodecs, s.CodecName), Forced: s.Disposition["forced"] == 1,
		})
	}
	return out
}

// ExtractSubtitle writes subtitle stream n (from 1) of path as SRT.
func ExtractSubtitle(ctx context.Context, t Tools, path string, n int, out string) error {
	var errOut bytes.Buffer
	err := proc.Run(ctx, proc.Options{Stderr: &errOut}, t.FFmpeg, "-nostdin", "-y", "-v", "error",
		"-i", path, "-map", fmt.Sprintf("0:s:%d", n-1), "-c:s", "srt", "-f", "srt", out)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return userr.New(fmt.Errorf("%w: %s", err, strings.TrimSpace(errOut.String())),
			fmt.Sprintf("Cannot read subtitle track %d of %s", n, path), "Only subtitles made of text can be translated, not pictures (PGS, DVD).")
	}
	return nil
}
