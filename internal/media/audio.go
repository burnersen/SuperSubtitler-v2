// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package media

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/burnersen/SuperSubtitler-v2/internal/proc"
	"github.com/burnersen/SuperSubtitler-v2/internal/userr"
)

// MonoFilter turns a track into the one 16 kHz channel the engine hears.
// Surround: the centre channel (the dialogue) loud, front left and right
// quietly, so music and effects do not cover the voices. channel >= 0
// takes exactly that physical channel.
// resample makes 16 kHz and keeps the file's timeline: a stretch the
// decoder cannot read (damaged or cut sound, seen in recordings) becomes
// silence instead of being left out, so every later subtitle stays at its
// moment.
const resample = "aresample=16000:async=1:first_pts=0"

func MonoFilter(s Stream, channel int) string {
	switch {
	case channel >= 0:
		return fmt.Sprintf("pan=mono|c0=c%d,"+resample, channel)
	case s.HasCentre() && s.namedLayout():
		// The voices sit on the centre; left and right only a little, for
		// the words that are mixed there (and the music stays quiet).
		return "pan=mono|c0=0.3*FL+0.3*FR+1.0*FC," + resample
	case s.HasCentre():
		return "pan=mono|c0=0.3*c0+0.3*c1+1.0*c2," + resample
	}
	return resample
}

// ExtractRaw writes audio track ordinal of path as raw 16 kHz mono float32
// (what ssv2-engine reads), from
// start for length seconds (length 0: to the end). progress gets the
// seconds done.
func ExtractRaw(ctx context.Context, t Tools, path string, s Stream, ordinal, channel int, start, length float64, out string, progress func(sec float64)) error {
	args := []string{"-nostdin", "-y", "-v", "error", "-progress", "pipe:1", "-nostats"}
	if start > 0 {
		args = append(args, "-ss", strconv.FormatFloat(start, 'f', 3, 64))
	}
	if length > 0 {
		args = append(args, "-t", strconv.FormatFloat(length, 'f', 3, 64))
	}
	args = append(args, "-i", path, "-map", fmt.Sprintf("0:a:%d", ordinal), "-vn", "-sn", "-dn",
		"-af", MonoFilter(s, channel), "-ac", "1", "-c:a", "pcm_f32le", "-f", "f32le", out)
	pr, pw := io.Pipe()
	go readProgress(pr, progress)
	var stderr strings.Builder
	err := proc.Run(ctx, proc.Options{Stdout: pw, Stderr: &stderr, Silence: 5 * time.Minute, Idle: true}, t.FFmpeg, args...)
	pw.Close() // ignore: ends readProgress
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return userr.New(fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.String())),
			"Cannot read the sound of track "+strconv.Itoa(ordinal+1)+" of "+path, "The file may be damaged. The log file has FFmpeg's message.")
	}
	return nil
}

// readProgress reads FFmpeg's -progress lines (out_time_us=...).
func readProgress(r io.Reader, progress func(float64)) {
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), "=")
		if ok && k == "out_time_us" && progress != nil {
			if us, err := strconv.ParseInt(v, 10, 64); err == nil && us >= 0 {
				progress(float64(us) / 1e6)
			}
		}
	}
	_, _ = io.Copy(io.Discard, r) // ignore: drain so FFmpeg never blocks
}
