// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package media

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/burnersen/SuperSubtitler-v2/internal/lang"
	"github.com/burnersen/SuperSubtitler-v2/internal/proc"
	"github.com/burnersen/SuperSubtitler-v2/internal/userr"
)

// Subtitle is one new subtitle track for Mux.
type Subtitle struct {
	Path    string // the .srt
	Lang    string // engine code
	Title   string // track name shown by players
	Default bool
}

// Codecs an MP4 carries well by stream copy. Deliberately conservative:
// FFmpeg can force more into an MP4, but players and TVs mostly refuse
// those, and playing everywhere is what MP4 is for.
var (
	mp4Video = map[string]bool{"h264": true, "hevc": true, "av1": true, "vp9": true,
		"mpeg4": true, "mpeg2video": true, "mpeg1video": true}
	mp4Audio = map[string]bool{"aac": true, "mp3": true, "mp2": true, "ac3": true, "eac3": true,
		"dts": true, "alac": true, "flac": true, "opus": true}
	mp4TextSubs = map[string]bool{"subrip": true, "mov_text": true, "webvtt": true, "text": true}
	mp4Names    = map[string]string{
		"hdmv_pgs_subtitle": "PGS picture subtitles (Blu-ray)",
		"dvd_subtitle":      "VobSub picture subtitles (DVD)",
		"dvb_subtitle":      "DVB picture subtitles",
		"ass":               "ASS/SSA subtitles (their styling would be lost)",
		"ssa":               "ASS/SSA subtitles (their styling would be lost)",
		"truehd":            "Dolby TrueHD audio",
		"vorbis":            "Vorbis audio",
		"vc1":               "VC-1 video",
	}
)

// Keep says which subtitle tracks the new video gets. The zero value keeps
// all of them. Audio and video tracks are never touched.
type Keep struct {
	OnlyNew bool     // drop every subtitle track of the original
	Langs   []string // engine codes: only subtitles of these languages, old and new; nil for all
}

// ParseKeep reads the setting keepSubtitles: "all", "new" or "de,en".
func ParseKeep(v string) Keep {
	switch v {
	case "", "all":
		return Keep{}
	case "new":
		return Keep{OnlyNew: true}
	}
	return Keep{Langs: strings.Split(v, ",")}
}

func (k Keep) lang(code string) bool {
	return len(k.Langs) == 0 || slices.Contains(k.Langs, code)
}

// keepsOld tells whether an old subtitle track stays.
func (k Keep) keepsOld(s Stream) bool {
	if k.OnlyNew {
		return false
	}
	return k.lang(lang.Code(s.Tags["language"]))
}

// Subs is the new subtitles that go into the video. A track of several
// languages ("mul", the original track) has its own switch and always goes.
func (k Keep) Subs(subs []Subtitle) []Subtitle {
	var out []Subtitle
	for _, s := range subs {
		if s.Lang == "mul" || k.lang(s.Lang) {
			out = append(out, s)
		}
	}
	return out
}

// MP4Problem names why a stream cannot go into an MP4, "" when it can.
func MP4Problem(s Stream) string {
	codec := strings.ToLower(s.CodecName)
	switch s.CodecType {
	case "video":
		if mp4Video[codec] || (s.Disposition["attached_pic"] == 1 && (codec == "mjpeg" || codec == "png")) {
			return ""
		}
	case "audio":
		if mp4Audio[codec] {
			return ""
		}
		if strings.HasPrefix(codec, "pcm_") {
			return "PCM audio (uncompressed)"
		}
	case "subtitle":
		if mp4TextSubs[codec] {
			return ""
		}
	case "attachment":
		return "attached files (e.g. fonts)"
	case "data":
		return "" // left out of every result (MuxArgs)
	}
	if name, ok := mp4Names[codec]; ok {
		return name
	}
	if codec == "" {
		codec = "unknown"
	}
	return codec + " " + s.CodecType
}

// MP4Problems lists, once each, why streams cannot go into an MP4.
func MP4Problems(streams []Stream) []string {
	var out []string
	seen := map[string]bool{}
	for _, s := range streams {
		if why := MP4Problem(s); why != "" && !seen[why] {
			seen[why] = true
			out = append(out, why)
		}
	}
	return out
}

// MuxArgs builds the FFmpeg call that copies every stream of the source and
// adds the subtitles. Nothing is encoded again. The first new default
// subtitle is the only default one; the source's subtitles lose that mark.
// Old subtitle tracks that keep does not want are left out.
func MuxArgs(src *Info, subs []Subtitle, keep Keep, mp4 bool, out string) []string {
	subs = keep.Subs(subs)
	args := []string{"-nostdin", "-y", "-v", "error", "-i", src.Path}
	for _, s := range subs {
		args = append(args, "-i", s.Path)
	}
	args = append(args, "-map", "0")
	// Data tracks (the timecode of a camera or a TV recording) go into
	// neither MKV nor MP4: FFmpeg ends with "codec not supported". They
	// are left out; nothing plays them.
	old := 0
	var toSRT []int // old subtitles MKV cannot take as they are
	for _, s := range src.Streams {
		switch {
		case s.CodecType == "data":
			args = append(args, "-map", "-0:"+strconv.Itoa(s.Index))
		case s.CodecType != "subtitle":
		case keep.keepsOld(s):
			if strings.EqualFold(s.CodecName, "mov_text") {
				toSRT = append(toSRT, old)
			}
			old++
		default:
			args = append(args, "-map", "-0:"+strconv.Itoa(s.Index))
		}
	}
	for i := range subs {
		args = append(args, "-map", strconv.Itoa(i+1)+":0")
	}
	args = append(args, "-c", "copy")
	if mp4 {
		args = append(args, "-c:s", "mov_text", "-movflags", "+faststart")
	} else {
		args = append(args, "-c:s", "copy")
		// Text subtitles stay as they are; new SRTs need no conversion
		// either. Those of an MP4 (mov_text) become SRT: MKV has no place
		// for them.
		for _, k := range toSRT {
			args = append(args, "-c:s:"+strconv.Itoa(k), "srt")
		}
	}
	for i := 0; i < old; i++ {
		args = append(args, "-disposition:s:"+strconv.Itoa(i), "0")
	}
	hasDefault := false
	for i, s := range subs {
		k := strconv.Itoa(old + i)
		args = append(args, "-metadata:s:s:"+k, "language="+lang.TrackTag(s.Lang, mp4))
		if s.Title != "" {
			args = append(args, "-metadata:s:s:"+k, "title="+s.Title)
		}
		disp := "0"
		if (s.Default || i == 0) && !hasDefault {
			disp, hasDefault = "default", true
		}
		args = append(args, "-disposition:s:"+k, disp)
	}
	if !mp4 {
		// MKV keeps attachments (fonts of ASS subtitles) and data streams.
		args = append(args, "-map_metadata", "0", "-map_chapters", "0")
	} else {
		args = append(args, "-map_metadata", "0", "-map_chapters", "0", "-f", "mp4")
	}
	return append(args, out)
}

// Mux writes out: the source with the new subtitles. It writes to a
// temporary name next to it and renames only after FFmpeg succeeded and the
// result can be read, so out is never half written.
func Mux(ctx context.Context, t Tools, src *Info, subs []Subtitle, keep Keep, mp4 bool, out string) error {
	tmp := out + ".part"
	if mp4 {
		tmp = strings.TrimSuffix(out, ".mp4") + ".part.mp4"
	} else {
		tmp = strings.TrimSuffix(out, ".mkv") + ".part.mkv"
	}
	defer os.Remove(tmp) // ignore: gone after the rename, else a leftover
	var stderr strings.Builder
	err := proc.Run(ctx, proc.Options{Stderr: &stderr, Silence: 10 * time.Minute, Stop: proc.FFmpegStop, Idle: true},
		t.FFmpeg, MuxArgs(src, subs, keep, mp4, tmp)...)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		msg := strings.TrimSpace(stderr.String())
		last := msg[strings.LastIndex(msg, "\n")+1:]
		if first, _, ok := strings.Cut(msg, "\n"); ok {
			last = first // the first line says what went wrong, the rest follows from it
		}
		return userr.New(fmt.Errorf("%w: %s", err, msg),
			"Cannot write "+out, "The subtitles (.srt) are finished anyway. FFmpeg says: "+last)
	}
	check, err := Probe(ctx, t, tmp)
	if err != nil {
		return err
	}
	want := len(keep.Subs(subs))
	for _, s := range src.Streams {
		if s.CodecType != "data" && (s.CodecType != "subtitle" || keep.keepsOld(s)) {
			want++
		}
	}
	if len(check.Streams) < want {
		return userr.New(fmt.Errorf("%d streams, expected %d", len(check.Streams), want),
			"The new video "+out+" is incomplete", "Please report it with the log file. The .srt files are finished.")
	}
	if err := os.Rename(tmp, out); err != nil {
		return userr.New(err, "Cannot save "+out, "Close the file in any player and try again.")
	}
	return nil
}

// ContainerNote explains why an MP4 became an MKV.
func ContainerNote(why []string) string {
	return "MKV instead of MP4: " + strings.Join(why, ", ") + " cannot go into an MP4"
}
