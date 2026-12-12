# Quality test sounds

Used by `.github/scripts/quality.py` (workflow Engine, job quality) to keep
the timing and the recognition from getting worse. All public domain:

- `film.flac`: the first 2 minutes of "His Girl Friday" (1940, public domain).
  `film.v1.json`: the word times SuperSubtitler 1 (faster-whisper) found in it,
  the reference.
- `mix.flac`: 40 s of the film (English), 30 s of "Peterchens Mondfahrt" read
  for LibriVox (German, public domain), 30 s of the film again.
- `music.flac`: made up tones and noise, with a sentence of the film starting
  at 12.08 s on top.
