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
	return s.Channels >= 6 || strings.Contains(s.ChannelLayout, "5.1") || strings.Contains(s.ChannelLayout, "7.1")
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
