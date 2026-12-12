# SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
# Copyright (C) 2026 burnersen
# SPDX-License-Identifier: GPL-3.0-only
"""wav2f32.py IN.wav OUT.f32: a 16 kHz mono 16 bit WAV as raw float32, the
input of ssv2-engine (the program makes it with FFmpeg; the engine's live
test has no FFmpeg)."""
import array
import sys
import wave

with wave.open(sys.argv[1]) as w:
    assert w.getframerate() == 16000 and w.getnchannels() == 1 and w.getsampwidth() == 2
    pcm = array.array("h", w.readframes(w.getnframes()))
array.array("f", (s / 32768.0 for s in pcm)).tofile(open(sys.argv[2], "wb"))
