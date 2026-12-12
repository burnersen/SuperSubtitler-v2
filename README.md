<div align="center">

**English** · [Deutsch](README.de.md)

# SuperSubtitler-v2

### Drop a video, get clean subtitles back. On Windows and Linux, at home or on a server.

**Automatic subtitles with whisper.cpp, on the processor or any graphics card.** One file, nothing to install.

[![CI](https://github.com/burnersen/SuperSubtitler-v2/actions/workflows/ci.yml/badge.svg)](https://github.com/burnersen/SuperSubtitler-v2/actions/workflows/ci.yml)
[![Windows x64 | ARM64](https://img.shields.io/badge/Windows-10%2F11%20x64%20%7C%20ARM64-0078D6?logo=windows)](#requirements)
[![Linux](https://img.shields.io/badge/Linux-x86__64%20%7C%20ARM64-FCC624?logo=linux&logoColor=black)](#requirements)
[![Made with Go](https://img.shields.io/badge/Made%20with-Go-00ADD8?logo=go)](#building-it-yourself)
[![License: GPLv3](https://img.shields.io/badge/License-GPLv3-blue)](#license)
[![Ko-fi](https://img.shields.io/badge/Ko--fi-Support%20me-FF5E5B?logo=kofi&logoColor=white)](https://ko-fi.com/burnersen)

**[⚡ Install in one line](#-install-one-line-nothing-else)** · **[⬇️ Download the latest release](https://github.com/burnersen/SuperSubtitler-v2/releases/latest)** · **[☕ Buy me a coffee](https://ko-fi.com/burnersen)**

*Free for everyone, at home or at work. Open source under the [GPLv3](#license).*

</div>

## ⚡ Install: one line, nothing else

Copy the line for your system into a terminal and press Enter. It downloads the newest version from GitHub and puts **SuperSubtitler-v2 into your start menu**, for your user, no admin needed. Then start it from the start menu: your browser opens its page.

**🐧 Linux** (x86_64 and ARM64, also a server used through remote desktop):
```
F=linux-$( [ "$(uname -m)" = aarch64 ] && echo aarch64 || echo x86_64 ); curl -fL -o /tmp/supersubtitler-v2 "https://github.com/burnersen/SuperSubtitler-v2/releases/latest/download/supersubtitler-v2-$F" && chmod +x /tmp/supersubtitler-v2 && /tmp/supersubtitler-v2 install
```

**🪟 Windows** (PowerShell, x64 and ARM64):
```
$f = "$env:TEMP\SuperSubtitler-v2.exe"; $a = if ($env:PROCESSOR_ARCHITECTURE -eq 'ARM64') { '-arm64' } else { '' }; Invoke-WebRequest "https://github.com/burnersen/SuperSubtitler-v2/releases/latest/download/SuperSubtitler-v2$a.exe" -OutFile $f; & $f install
```

- **Update:** one click on **Update** in the page (from 0.1.4 on), or run the same line again. Your settings stay. A copy of an older version that still runs is ended by itself at the next start, as long as it is not working on videos.
- **Remove:** `supersubtitler-v2 uninstall` (Windows: `& "$env:LOCALAPPDATA\Programs\SuperSubtitler-v2\SuperSubtitler-v2.exe" uninstall`).
- **Without a terminal:** download the file for your computer from the [latest release](https://github.com/burnersen/SuperSubtitler-v2/releases/latest) and start it (Windows: double click). It works right there, installing is optional.

The first start downloads the speech engine, FFmpeg and a speech model once (about 1 GB), from the tested copies in this repository. After that it works without the internet.

## 🎬 Use it

<p align="center"><img src="docs/screenshots/add-en.png" alt="Adding videos: pick what to use from the video and click what you want to get" width="760"></p>

1. Start SuperSubtitler-v2. Its page opens in your browser.
2. Click **Add videos** and pick videos or whole folders. For one video you click what to use (which audio track, or subtitles that are there) and what you want: subtitle languages (German and English first), MKV, MP4 or only `.srt`. A line at the bottom says in plain words what you will get. **Start**.
3. Done. You get `film.en.srt` (one per language spoken) and `film.subbed.mkv` with the subtitles inside, next to the video.

> 💜 **Using SuperSubtitler-v2 and happy with it?** A ⭐ on GitHub is the easiest way to let me know,
> and it does more than you'd think: stars are how small projects like this one qualify for
> free code signing, which makes the Windows warning go away for everyone. Or
> [tell me what you use it for](https://github.com/burnersen/SuperSubtitler-v2/issues/new), I read every message.
> Thanks for being here!

---

## ✨ What it does

- **Every audio track, every language:** it listens to each track, finds out which language is spoken there (also when the file says otherwise) and writes subtitles for the best track of every language. Commentary and audio description tracks are left out by themselves.
- **Finds the voices:** in 5.1 and 7.1 sound the voices sit on the centre channel; it takes that one. When the channels were mixed up, it hears them one by one and takes the one with the voices.
- **Clean subtitles:** a silence filter keeps it from making things up in music and pauses, and a cleaner removes the usual leftovers ("Subtitles by …", a channel's name). You edit its words in Settings > Filter words, and "Take over an old list" reads the list of SuperSubtitler 1.
- **Subtitles as they should be:** at most 42 characters per line, two lines, readable speed, no flicker, timed to the words. All of it can be set.
- **MKV or MP4:** a copy of the video with every track kept and the new subtitles inside, with their language set. Or only the `.srt` files.
- **Watched folder:** every video that lands in a folder you choose gets subtitles by itself.
- **Recordings too:** anything with sound works, not only videos: voice memos of a phone (`.m4a`), `.mp3`, `.wav`, `.flac`, `.ogg`, `.opus`, `.aiff`, `.caf`, `.amr` and more. A recording gets its `.srt` and a `.txt` with the plain text in paragraphs, each with the time it starts.
- **Choose files your way:** the file window of your system (Windows Explorer, the file window of a Linux desktop) with several files at once (they show up as a plain list: remove one with ×, add more, or clear the list), the folder list of the page where there is no file window, or drag files and folders from the file manager onto the page. Dragged files are copied to the program first (the browser does not tell where they lie); their results go to the output folder of the settings, else `Documents/SuperSubtitler-v2`.
- **The queue goes on:** after a restart of the program or the computer, the videos that waited go on by themselves. A sound (and a message of the browser when the page is in the background) tells when a video is done.
- **Subtitles in your language:** it translates the subtitles into other languages too, for example German subtitles for an English film (`-to:de`, or "Also subtitles in" on the page). The translator (MADLAD-400 by Google, about 400 languages) is downloaded once, only when you use it. The speech model can also write English subtitles for anything directly.
- **Translate subtitles that are there:** a video that already has good subtitles (a track or an `.srt` next to it) gets them in other languages, line by line with the same times, without hearing the sound ("Translate existing subtitles" on the page, or `-fromsub`).
- **Other languages inside a track:** an English song or a Russian scene in a German film is written down in its own language and translated into German for the German subtitles.
- **Music and concerts:** with "Music or concert" (or `-music`) the sung text gets subtitles too, a song in another language included.
- **Original track:** when another language comes up (an English song in a German show), you get the track in its language (the song translated) and an "Original" track with everything as it was said or sung, each part in its own language (`name.original.srt`). With "Also subtitles in" you add whole tracks in your languages, for example Original, German and English.
- **You choose the subtitle tracks:** keep the old subtitle tracks of the video, only the new ones, or only certain languages. Audio tracks always stay.
- **Processor or graphics card:** runs on any processor; any graphics card with a Vulkan driver (NVIDIA, AMD, Intel) makes it much faster.
- **Your files are safe:** the video is never changed; results are written next to it. Nothing is uploaded anywhere, the page runs on this computer only.

## 🖥️ The page

<p align="center"><img src="docs/screenshots/settings-en.png" alt="Settings: ready subtitle layouts with a live example, sliders instead of numbers" width="760"></p>

Start the program and its page opens in your browser: everything is clicked, no codes to type. The settings use switches, buttons and sliders with words at their ends, folders are chosen in the file window, and the subtitle layout has ready layouts with a live example; a queue with the progress of every video, a folder browser of this computer, the choice of audio tracks, every setting with its explanation, in German or English. Everything that runs can be stopped and shows what it does right now: listening to the audio tracks, downloads, videos in the queue. Videos this program made (`name.subbed.mkv`) are shown greyed out with "already has subtitles" and are never worked on again. Under **Appearance** you choose the size of the page, light, dark or black, an accent colour and the corners.

The page listens on `127.0.0.1` only, never on the network, and only the browser tab the program opened may use it. **Another browser** on the same computer: press "Open in another browser" at the bottom of the page and paste the address it shows there, or run `SuperSubtitler-v2 link` (the address holds a key; without it the page says "forbidden").

**On a server**, use it like at home: sign in with remote desktop (for example xrdp), run `supersubtitler-v2-linux-x86_64 install` once, and start it from the start menu. Without a desktop, use the command line below, or reach the page through an SSH tunnel: `ssh -L 47830:127.0.0.1:47830 your-server`.

It runs well next to other programs on the same computer: its own port (47830, changeable) and its own folders.

## 🚀 Command line

```
SuperSubtitler-v2                     the page (also: serve)
SuperSubtitler-v2 [flags] FILE|FOLDER...
SuperSubtitler-v2 setup               download everything now (then it works offline)
SuperSubtitler-v2 install             into the start menu and onto the desktop (for your user, no admin)
SuperSubtitler-v2 link                the address of the running page, for another browser
SuperSubtitler-v2 uninstall           out again (settings and models stay)
```

| Flag | What it does |
|---|---|
| `-lang:de` | The language spoken (skips the detection) |
| `-to:de` | Also subtitles in these languages, translated (`-to:de,fr`; `-to:none` for none) |
| `-fromsub:2` | Translate the subtitle track 2 of the video (or an `.srt` file: `-fromsub:film.en.srt`) instead of hearing the sound; needs `-to` |
| `-music` | Music or a concert: the silence filter is off, so sung text is heard too |
| `-translate` | Subtitles in English, whatever is spoken (by the speech model) |
| `-track:1,3` | Only these audio tracks (counted from 1) |
| `-channel:2` | Only this channel of the track (counted from 0) |
| `-model:best` | `fast`, `balanced` (default) or `best` |
| `-mp4`, `-mkv` | The format of the video with subtitles |
| `-srtonly` | Only the `.srt` files |
| `-out:FOLDER` | Results into this folder |
| `-force` | Again, even when subtitles are there |
| `-cpu` | The processor only, no graphics card |
| `-nowait` | No "press Enter" at the end (scripts) |
| `-version` | Print the version and exit |
| `-debug` | Write more details to the log file |

**Exit codes**, for scripts:

| Code | Meaning |
|---|---|
| `0` | Everything done |
| `1` | Something failed; the message says what to do |
| `2` | Wrong call (unknown flag, no file given) |
| `3` | Stopped by the user (Ctrl+C) |

## 🧠 Speech models

| Setting | Model | Size | |
|---|---|---|---|
| `fast` | whisper small | 260 MB | quick, good for clear speech |
| `balanced` | whisper large-v3-turbo | 870 MB | the default: nearly as good as the best, much faster |
| `best` | whisper large-v3 | 1.1 GB | the most accurate; also the one that translates into English |

Every file the program downloads (engine, FFmpeg, models) is pinned in [`internal/runtime/runtime.json`](internal/runtime/runtime.json) with its size and SHA-256 and comes from the release [`runtime`](https://github.com/burnersen/SuperSubtitler-v2/releases/tag/runtime) of this repository first, from its original source second. You can also put the files into `runtime/downloads` yourself (offline computers). With `newestFiles=true` it takes the newest versions from their original sources instead.

## ⚙️ Settings

The page has every setting under **Settings**. They are kept in a settings file, which the command line reads too: every setting with its default and a comment. A value that is not valid is reported and its default is used. When a new version brings new settings, each one is added at its place in the file; your own lines stay as they are, and the old file is kept next to it as `.bak`.

| Setting | Default | Meaning |
|---|---|---|
| `uiLanguage` | `auto` | Language of the web page and messages: auto (the system's), en or de. |
| `model` | `balanced` | Speech model: fast (small, 260 MB), balanced (large-v3-turbo, 870 MB) or best (large-v3, 1.1 GB, also translates into English). Or the path of an own ggml model file. |
| `gpu` | `true` | Use a graphics card when there is one (any card with a Vulkan driver: NVIDIA, AMD, Intel). false: the processor only. |
| `threads` | `0` | Processor cores for the speech engine (0 = all of them, 1 to 256). |
| `container` | `mkv` | The video with subtitles: mkv (keeps every track) or mp4 (plays on more TVs and phones; becomes mkv when a track does not fit, with the reason). |
| `srtOnly` | `false` | true: only the .srt files, no video with the subtitles inside. |
| `keepSubtitles` | `all` | Which subtitle tracks the new video gets: all (those of the original and the new ones), new (only the new ones), or languages like de,en (old and new ones of these languages only). Audio tracks always stay as they are. |
| `translateTo` | `en` | Also subtitles in these languages, translated from what is spoken (like de, or de,fr). Empty: only the spoken language. A language that is spoken in the file already is not translated. Needs the translator (MADLAD-400, 1.8 GB, downloaded once); on 4 processor cores it takes about a quarter of the film's length, a graphics card is much faster. |
| `outputFolder` | `` | Folder for the results. Empty: next to the video. |
| `watchFolder` | `` | Watched folder: every video that lands there (also in folders inside it) gets subtitles by itself while the program runs. Empty: off. |
| `silenceFilter` | `true` | Silence filter: subtitles only while someone speaks, nothing made up in music or silence (true or false). |
| `silenceThreshold` | `0.5` | How sure the silence filter must be that it hears speech (0.1 to 0.9; lower finds quiet speech, higher ignores more noise). |
| `silencePadMs` | `200` | Milliseconds of sound kept before and after speech (0 to 2000). |
| `otherLanguages` | `true` | Other languages: a part in another language (an English song in a German film) is written down in its language and translated into the track's language (true or false). |
| `originalTrack` | `true` | Original track: when parts in other languages are heard, one more track has every part as it was said or sung, each in its own language (true or false). |
| `beamSize` | `5` | How many guesses the engine weighs per word (1 to 10; more is a little better and slower). |
| `prompt` | `` | Words the engine should know: names, places, terms (optional). |
| `maxCharsPerLine` | `42` | Longest line of a subtitle in characters (20 to 80). |
| `maxLines` | `2` | Lines per subtitle (1 to 3). |
| `maxCharsPerSecond` | `17` | Reading speed: characters per second at most (5 to 40); a subtitle stays longer when it is faster. |
| `minDurationMs` | `833` | Shortest time a subtitle is shown, in milliseconds (200 to 5000). |
| `maxDurationMs` | `7000` | Longest time a subtitle is shown, in milliseconds (1000 to 20000). |
| `minGapMs` | `83` | Pause between two subtitles against flicker, in milliseconds (0 to 1000). |
| `newSubtitleAfterMs` | `500` | A pause in speech this long starts a new subtitle, in milliseconds (100 to 5000). |
| `port` | `47830` | Port of the web page on this computer (1024 to 65535). It listens on 127.0.0.1 only, never on the network. |
| `openBrowser` | `true` | Open the web page in the browser when the program starts (true or false). |
| `checkFiles` | `true` | Use downloaded and hand-placed files only when size and SHA-256 match the built-in list (true). false: take any file of the right name, for own versions. |
| `newestFiles` | `false` | true: download the newest FFmpeg and speech models from their original source instead of the tested, pinned ones (not checked). |
| `enginePath` | `` | Path of an own ssv2-engine. Empty: the built-in one. |
| `ffmpegPath` | `` | Path of an own ffmpeg (ffprobe next to it), or system for the one installed on this computer. Empty: the built-in one. |

## 📁 Where its files live

| What | Windows | Linux |
|---|---|---|
| Settings | `%APPDATA%\SuperSubtitler-v2\SuperSubtitler-v2.ini` | `~/.config/supersubtitler-v2/supersubtitler-v2.ini` |
| Cleaner list | `cleaner.txt` next to the settings | `cleaner.txt` next to the settings |
| Engine, FFmpeg, models | `%LOCALAPPDATA%\SuperSubtitler-v2\runtime` | `~/.local/state/supersubtitler-v2/runtime` |
| Log | `%LOCALAPPDATA%\SuperSubtitler-v2\logs\supersubtitler-v2.log` | `~/.local/state/supersubtitler-v2/supersubtitler-v2.log` |

**Portable:** put an empty file `portable.txt` next to the exe, and everything stays in that folder. The log never grows past 2 MB; three older parts are kept.

## 💻 Requirements

Windows 10 or 11 (x64 or ARM64), or Linux (x86_64 or ARM64) with glibc 2.35 or newer (Ubuntu 22.04, Debian 12 and later). A browser for the page. Nothing else: no Python, no installed FFmpeg.

A graphics card is optional. Any card with a Vulkan driver is used by itself (NVIDIA, AMD, Intel; on Linux the package of your driver usually brings it). Without one, the processor does the work, only slower.

<a id="smartscreen"></a>
**Windows SmartScreen** may warn because the files are not digitally signed yet. Choose "More info", then "Run anyway". Every release is built by GitHub Actions from this repository, never on a private PC, and `SHA256SUMS.txt` in the release lists the checksum of every file.

## 🔧 Building it yourself

You need Go (the version in [`go.mod`](go.mod)).

```
go test ./...
go build -o SuperSubtitler-v2.exe .
```

A local build calls itself version `dev`; releases get their version from the tag. The speech engine (`engine/`, a small driver around [whisper.cpp](https://github.com/ggml-org/whisper.cpp)) is built by the workflow [Engine](.github/workflows/engine.yml) for all four systems, the translator (`translate/`, on [llama.cpp](https://github.com/ggml-org/llama.cpp)) by [Translator](.github/workflows/translator.yml).

## 📜 License

GPL-3.0-only, see [LICENSE](LICENSE). Free to use, at home and at work.

It downloads and uses: [whisper.cpp](https://github.com/ggml-org/whisper.cpp) (MIT), the Whisper models of OpenAI (MIT) in the ggml format, the [Silero VAD](https://github.com/snakers4/silero-vad) model (MIT), for translations [llama.cpp](https://github.com/ggml-org/llama.cpp) (MIT) with Google's [MADLAD-400](https://huggingface.co/google/madlad400-3b-mt) model (Apache 2.0), and [FFmpeg](https://ffmpeg.org) (GPL builds by [gyan.dev](https://www.gyan.dev/ffmpeg/builds/) and [BtbN](https://github.com/BtbN/FFmpeg-Builds)).

## 💬 Feedback

Found a bug or have an idea? [Open an issue](https://github.com/burnersen/SuperSubtitler-v2/issues). Please attach the log file (see above) and say what you did and what happened.
