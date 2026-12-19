<div align="center">

**English** · [Deutsch](README.de.md)

# SuperSubtitler-v2

### Drop a video, get clean subtitles back. On Windows and Linux, at home or on a server.

**Automatic subtitles with whisper.cpp, on the processor or any graphics card.** One file, nothing to install.

[![CI](https://github.com/burnersen/SuperSubtitler-v2/actions/workflows/ci.yml/badge.svg)](https://github.com/burnersen/SuperSubtitler-v2/actions/workflows/ci.yml)
[![Windows x64 | ARM64](https://img.shields.io/badge/Windows-10%2F11%20x64%20%7C%20ARM64-0078D6?logo=windows)](#-requirements)
[![Linux](https://img.shields.io/badge/Linux-x86__64%20%7C%20ARM64-FCC624?logo=linux&logoColor=black)](#-requirements)
[![Made with Go](https://img.shields.io/badge/Made%20with-Go-00ADD8?logo=go)](MANUAL.md#-building-it-yourself)
[![License: GPLv3](https://img.shields.io/badge/License-GPLv3-blue)](#-license)
[![Ko-fi](https://img.shields.io/badge/Ko--fi-Support%20me-FF5E5B?logo=kofi&logoColor=white)](https://ko-fi.com/burnersen)

**[⚡ Install in one line](#-install-one-line-nothing-else)** · **[⬇️ Download the latest release](https://github.com/burnersen/SuperSubtitler-v2/releases/latest)** · **[☕ Buy me a coffee](https://ko-fi.com/burnersen)**

*Free for everyone, at home or at work. Open source under the [GPLv3](#-license).*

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

## ✨ What it does, in short

- **Every audio track, every language:** finds the spoken language of each track and writes subtitles for the best track of every language.
- **Clean subtitles:** a silence filter against made-up lines, a cleaner for the usual leftovers, readable lines timed to the words.
- **Subtitles in your language:** translation into some 400 languages, also for subtitles that are already there.
- **MKV, MP4 or only `.srt`**, watched folder, recordings and voice memos too, a queue that survives a restart.
- **Processor or any graphics card** (Vulkan: NVIDIA, AMD, Intel). Nothing is uploaded, everything runs on your computer.

## 📖 More

**[Full guide](MANUAL.md):** everything it does in detail, the page and using it on a server, the command line, speech models, all settings, where its files live and building it yourself.

## 💻 Requirements

Windows 10 or 11 (x64 or ARM64), or Linux (x86_64 or ARM64) with glibc 2.35 or newer (Ubuntu 22.04, Debian 12 and later). A browser for the page. Nothing else: no Python, no installed FFmpeg.

A graphics card is optional. Any card with a Vulkan driver is used by itself (NVIDIA, AMD, Intel; on Linux the package of your driver usually brings it). Without one, the processor does the work, only slower.

<a id="smartscreen"></a>
**Windows SmartScreen** may warn because the files are not digitally signed yet. Choose "More info", then "Run anyway". Every release is built by GitHub Actions from this repository, never on a private PC, and `SHA256SUMS.txt` in the release lists the checksum of every file.

## 📜 License

GPL-3.0-only, see [LICENSE](LICENSE). Free to use, at home and at work.

It downloads and uses: [whisper.cpp](https://github.com/ggml-org/whisper.cpp) (MIT), the Whisper models of OpenAI (MIT) in the ggml format, the [Silero VAD](https://github.com/snakers4/silero-vad) model (MIT), for translations [llama.cpp](https://github.com/ggml-org/llama.cpp) (MIT) with Google's [MADLAD-400](https://huggingface.co/google/madlad400-3b-mt) model (Apache 2.0), and [FFmpeg](https://ffmpeg.org) (GPL builds by [gyan.dev](https://www.gyan.dev/ffmpeg/builds/) and [BtbN](https://github.com/BtbN/FFmpeg-Builds)).

## 💬 Feedback

Found a bug or have an idea? [Open an issue](https://github.com/burnersen/SuperSubtitler-v2/issues). Please attach the log file ([where it is](MANUAL.md#-where-its-files-live)) and say what you did and what happened.
