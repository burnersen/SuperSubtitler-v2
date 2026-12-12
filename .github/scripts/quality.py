# SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
# Copyright (C) 2026 burnersen
# SPDX-License-Identifier: GPL-3.0-only
#
# Quality test of the speech engine: what SuperSubtitler-v2 reached must not
# get worse. Hears the sounds of testdata/quality with the given engine and
# model and fails when
#   - word times are further from SuperSubtitler 1 than allowed, or words
#     are missing (a lost sentence),
#   - a sentence over music starts too late,
#   - a part in another language is not found, or found where there is none.
#
#   python quality.py ENGINE MODEL VAD_MODEL TESTDATA_DIR
import difflib
import json
import os
import re
import statistics
import subprocess
import sys
import tempfile

engine, model, vad, data = sys.argv[1:5]
LEAD = 0.15  # s, as dtwLeadMs on the Go side: a word starts this much before its aligned moment
failed = []


def hear(name, *extra, music=False):
    f32 = os.path.join(tempfile.gettempdir(), name + ".f32")
    subprocess.run(["ffmpeg", "-v", "error", "-y", "-i", os.path.join(data, name + ".flac"),
                    "-ac", "1", "-ar", "16000", "-f", "f32le", f32], check=True)
    out = subprocess.run([engine, "transcribe", "--model", model, "--audio", f32, "--language", "en",
                          *([] if music else ["--vad-model", vad]), "--beam", "5", "--dtw", "turbo",
                          "--prompt", "Hello, welcome. How are you? I'm fine, thanks.", *extra],
                         check=True, capture_output=True)
    return json.loads(out.stdout.decode("utf-8", "replace"))


def words(result):
    """Words with their start (s) as the Go side makes them: tokens glued, td - lead."""
    ws = []
    for seg in result["segments"]:
        cur = None
        for t in seg["tokens"]:
            b = bytes.fromhex(t["hex"])
            if b.startswith(b"[_"):
                continue
            if b.startswith(b" ") or cur is None:
                if cur:
                    ws.append(cur)
                cur = [b, t.get("td", t["t0"]) / 1000 - LEAD]
            else:
                cur[0] += b
        if cur:
            ws.append(cur)
    return [(w.decode("utf-8", "replace"), start) for w, start in ws]


def norm(w):
    return re.sub(r"[^a-z0-9]", "", w.lower())


def check(ok, what):
    print(("ok    " if ok else "FAIL  ") + what)
    if not ok:
        failed.append(what)


# 1. Timing and completeness against SuperSubtitler 1.
# The clip ends in the middle of a sentence; its last seconds are left out.
ref = [w for w in json.load(open(os.path.join(data, "film.v1.json"))) if w[1] <= 110]
got = words(hear("film"))
sm = difflib.SequenceMatcher(None, [norm(w[2]) for w in ref], [norm(w) for w, _ in got], autojunk=False)
pairs = [(ref[a + k], got[b + k]) for a, b, n in sm.get_matching_blocks() for k in range(n)]
err = [abs(g[1] - r[0]) for r, g in pairs]
share = len(pairs) / len(ref)
check(share >= 0.90, f"film: {len(pairs)} of {len(ref)} words of SuperSubtitler 1 found ({share:.0%}, at least 90 %)")
check(statistics.mean(err) <= 0.12, f"film: word starts {statistics.mean(err):.3f} s off on average (at most 0.12 s)")
far = sum(e > 1 for e in err)
check(far == 0, f"film: {far} words more than 1 s off (none allowed)")

# 2. A sentence over music: found, and on time.
got = words(hear("music"))
first = next((s for w, s in got if norm(w)), None)
text = " ".join(w.strip() for w, _ in got).lower()
check(first is not None and abs(first - 12.08) <= 0.5, f"music: first word at {first} s (spoken at 12.08 s, 0.5 s allowed)")
check(all(w in text for w in ("such a", "latin", "mother")), "music: the sentences over the music are written down: " + text)

# 3. Another language inside the track: German from 40 s to 70 s in English.
segs = hear("mix", "--other-languages")["segments"]
inside = [s for s in segs if 42000 <= s["t0"] <= 68000]
outside = [s for s in segs if s["t1"] < 38000 or s["t0"] > 72000]
de = sum(s.get("lang") == "de" for s in inside)
check(inside and de >= 0.8 * len(inside), f"mix: {de} of {len(inside)} segments of the German part found as German")
wrong = sum(bool(s.get("lang")) for s in outside)
check(wrong == 0, f"mix: {wrong} segments of the English parts taken for another language (none allowed)")

# 4. The same in music mode (no silence filter, one pass over the whole
# track): the language is checked piece by piece, gaps included.
segs = hear("mix", "--other-languages", music=True)["segments"]
inside = [s for s in segs if 42000 <= s["t0"] <= 68000]
outside = [s for s in segs if s["t1"] < 38000 or s["t0"] > 72000]
de = sum(s.get("lang") == "de" for s in inside)
check(inside and de >= 0.8 * len(inside), f"mix, music mode: {de} of {len(inside)} segments of the German part found as German")
wrong = sum(bool(s.get("lang")) for s in outside)
check(wrong == 0, f"mix, music mode: {wrong} segments of the English parts taken for another language (none allowed)")

if failed:
    print(f"\n{len(failed)} quality checks failed")
    sys.exit(1)
print("\nall quality checks passed")
