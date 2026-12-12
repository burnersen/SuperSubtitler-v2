// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package media

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// An MP4 of a camera or a TV recording has a timecode (data) track and
// its subtitles as mov_text. Neither MKV nor MP4 takes the data track, and
// MKV not mov_text: before, both made FFmpeg fail. Runs where FFmpeg is
// installed.
func TestAnMP4WithTimecodeAndItsSubtitlesIsMuxed(t *testing.T) {
	ffmpeg, err1 := exec.LookPath("ffmpeg")
	ffprobe, err2 := exec.LookPath("ffprobe")
	if err1 != nil || err2 != nil {
		t.Skip("no FFmpeg here")
	}
	dir := t.TempDir()
	srt := filepath.Join(dir, "a.de.srt")
	if err := os.WriteFile(srt, []byte("1\n00:00:01,000 --> 00:00:02,000\nHallo\n\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(dir, "a.mp4")
	gen := exec.Command(ffmpeg, "-v", "error", "-y", "-f", "lavfi", "-i", "testsrc2=size=160x120:rate=25", "-f", "lavfi", "-i", "sine=f=440",
		"-i", srt, "-t", "3", "-map", "0:v", "-map", "1:a", "-map", "2", "-c:v", "libx264", "-c:a", "aac", "-c:s", "mov_text", "-timecode", "00:00:00:00", src)
	if out, err := gen.CombinedOutput(); err != nil {
		t.Skipf("cannot make the test video: %v %s", err, out)
	}
	tools := Tools{FFmpeg: ffmpeg, FFprobe: ffprobe}
	info, err := Probe(context.Background(), tools, src)
	if err != nil {
		t.Fatal(err)
	}
	if why := MP4Problems(info.Streams); len(why) > 0 {
		t.Errorf("an MP4 that fits into an MP4 became an MKV: %v", why)
	}
	subs := []Subtitle{{Path: srt, Lang: "de", Title: "Deutsch", Default: true}}
	for _, mp4 := range []bool{false, true} {
		out := filepath.Join(dir, "a.subbed.mkv")
		if mp4 {
			out = filepath.Join(dir, "a.subbed.mp4")
		}
		if err := Mux(context.Background(), tools, info, subs, ParseKeep("all"), mp4, out); err != nil {
			t.Fatalf("mp4 %v: %v", mp4, err)
		}
		got, err := Probe(context.Background(), tools, out)
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, s := range got.Streams {
			if s.CodecType == "subtitle" {
				n++
			}
		}
		if n != 2 {
			t.Errorf("mp4 %v: %d subtitle tracks, want the old and the new one", mp4, n)
		}
	}
}
