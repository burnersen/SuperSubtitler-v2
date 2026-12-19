<div align="center">

[English](README.md) · **Deutsch**

# SuperSubtitler-v2

### Video rein, saubere Untertitel raus. Unter Windows und Linux, zu Hause oder auf dem Server.

**Automatische Untertitel mit whisper.cpp, auf dem Prozessor oder jeder Grafikkarte, und Übersetzung in andere Sprachen.** Eine Datei, nichts zu installieren.

[![CI](https://github.com/burnersen/SuperSubtitler-v2/actions/workflows/ci.yml/badge.svg)](https://github.com/burnersen/SuperSubtitler-v2/actions/workflows/ci.yml)
[![Windows x64 | ARM64](https://img.shields.io/badge/Windows-10%2F11%20x64%20%7C%20ARM64-0078D6?logo=windows)](#-voraussetzungen)
[![Linux](https://img.shields.io/badge/Linux-x86__64%20%7C%20ARM64-FCC624?logo=linux&logoColor=black)](#-voraussetzungen)
[![Made with Go](https://img.shields.io/badge/Made%20with-Go-00ADD8?logo=go)](ANLEITUNG.md#-selbst-bauen)
[![License: GPLv3](https://img.shields.io/badge/License-GPLv3-blue)](#-lizenz)
[![Ko-fi](https://img.shields.io/badge/Ko--fi-Support%20me-FF5E5B?logo=kofi&logoColor=white)](https://ko-fi.com/burnersen)

**[⚡ Installieren mit einer Zeile](#-installieren-eine-zeile-sonst-nichts)** · **[⬇️ Neueste Version herunterladen](https://github.com/burnersen/SuperSubtitler-v2/releases/latest)** · **[☕ Spendier mir einen Kaffee](https://ko-fi.com/burnersen)**

*Kostenlos für alle, privat und im Beruf. Open Source unter der [GPLv3](#-lizenz).*

</div>

## ⚡ Installieren: eine Zeile, sonst nichts

Kopiere die Zeile für dein System in ein Terminal und drücke Enter. Sie lädt die neueste Version von GitHub und legt **SuperSubtitler-v2 in dein Startmenü** und auf den Desktop, für deinen Benutzer, ohne Admin-Rechte. Dann startest du es aus dem Startmenü: dein Browser öffnet seine Seite.

**🐧 Linux** (x86_64 und ARM64, auch ein Server per Remote Desktop):
```
F=linux-$( [ "$(uname -m)" = aarch64 ] && echo aarch64 || echo x86_64 ); curl -fL -o /tmp/supersubtitler-v2 "https://github.com/burnersen/SuperSubtitler-v2/releases/latest/download/supersubtitler-v2-$F" && chmod +x /tmp/supersubtitler-v2 && /tmp/supersubtitler-v2 install
```

**🪟 Windows** (PowerShell, x64 und ARM64):
```
$f = "$env:TEMP\SuperSubtitler-v2.exe"; $a = if ($env:PROCESSOR_ARCHITECTURE -eq 'ARM64') { '-arm64' } else { '' }; Invoke-WebRequest "https://github.com/burnersen/SuperSubtitler-v2/releases/latest/download/SuperSubtitler-v2$a.exe" -OutFile $f; & $f install
```

- **Update:** ein Klick auf **Update** auf der Seite, oder dieselbe Zeile noch einmal ausführen. Deine Einstellungen bleiben.
- **Entfernen:** `supersubtitler-v2 uninstall` (Windows: `& "$env:LOCALAPPDATA\Programs\SuperSubtitler-v2\SuperSubtitler-v2.exe" uninstall`).
- **Ohne Terminal:** die Datei für deinen Rechner aus dem [neuesten Release](https://github.com/burnersen/SuperSubtitler-v2/releases/latest) laden und starten (Windows: Doppelklick). Es läuft direkt, Installieren ist freiwillig.

Beim ersten Start werden die Sprach-Engine, FFmpeg und ein Sprachmodell einmal heruntergeladen (etwa 1 GB), aus den geprüften Kopien in diesem Repository. Danach geht es ohne Internet.

## 🎬 So geht's

<p align="center"><img src="docs/screenshots/add-de.png" alt="Videos hinzufügen: anklicken, was aus dem Video genommen wird und was du bekommen willst" width="760"></p>

1. SuperSubtitler-v2 starten. Die Seite öffnet sich im Browser.
2. **Videos hinzufügen** klicken, Videos oder ganze Ordner auswählen. Bei einem Video klickst du an, was genommen wird (welche Tonspur, oder vorhandene Untertitel) und was du haben willst: Untertitel-Sprachen (Deutsch und Englisch vorne), MKV, MP4 oder nur `.srt`. Unten steht in einem Satz, was du bekommst. **Starten**.
3. Fertig. Neben dem Video liegen `film.en.srt` (eine pro gesprochener Sprache, dazu eine pro Übersetzung) und `film.subbed.mkv` mit den Untertiteln drin.

> 💜 **Nutzt du SuperSubtitler-v2 und bist zufrieden?** Ein ⭐ auf GitHub ist der einfachste Weg, es mir zu sagen,
> und es hilft mehr als gedacht: Über Sterne kommen kleine Projekte wie dieses an kostenlose Code-Signierung,
> dann verschwindet die Windows-Warnung für alle. Oder
> [erzähl mir, wofür du es nutzt](https://github.com/burnersen/SuperSubtitler-v2/issues/new), ich lese jede Nachricht.

---

## ✨ Was es kann, kurz

- **Jede Tonspur, jede Sprache:** erkennt die gesprochene Sprache jeder Spur und schreibt Untertitel für die beste Spur jeder Sprache.
- **Saubere Untertitel:** ein Stillefilter gegen erfundene Zeilen, ein Reiniger für die üblichen Reste, gut lesbare Zeilen passend zu den Wörtern.
- **Untertitel in deiner Sprache:** Übersetzung in rund 400 Sprachen, auch für Untertitel, die schon da sind.
- **MKV, MP4 oder nur `.srt`**, überwachter Ordner, auch Aufnahmen und Sprachmemos, eine Warteschlange, die einen Neustart übersteht.
- **Prozessor oder jede Grafikkarte** (Vulkan: NVIDIA, AMD, Intel). Nichts wird hochgeladen, alles läuft auf deinem Rechner.

## 📖 Mehr

**[Ausführliche Anleitung](ANLEITUNG.md):** alles, was es kann, im Detail, die Seite und der Einsatz auf dem Server, die Kommandozeile, Sprachmodelle, alle Einstellungen, wo die Dateien liegen und selbst bauen.

## 💻 Voraussetzungen

Windows 10 oder 11 (x64 oder ARM64), oder Linux (x86_64 oder ARM64) mit glibc 2.35 oder neuer (Ubuntu 22.04, Debian 12 und später). Ein Browser für die Seite. Sonst nichts: kein Python, kein installiertes FFmpeg. Eine Grafikkarte ist freiwillig.

**Windows SmartScreen** warnt eventuell, weil die Dateien noch nicht digital signiert sind. "Weitere Informationen", dann "Trotzdem ausführen". Jedes Release baut GitHub Actions aus diesem Repository, `SHA256SUMS.txt` im Release listet die Prüfsummen.

## 📜 Lizenz

GPL-3.0-only, siehe [LICENSE](LICENSE). Kostenlos, privat und im Beruf. Es lädt und nutzt: [whisper.cpp](https://github.com/ggml-org/whisper.cpp) (MIT), die Whisper-Modelle von OpenAI (MIT), [Silero VAD](https://github.com/snakers4/silero-vad) (MIT), [llama.cpp](https://github.com/ggml-org/llama.cpp) (MIT) mit [MADLAD-400](https://huggingface.co/google/madlad400-3b-mt) (Apache 2.0) und [FFmpeg](https://ffmpeg.org) (GPL).

## 💬 Rückmeldung

Fehler gefunden oder eine Idee? [Issue aufmachen](https://github.com/burnersen/SuperSubtitler-v2/issues), gern auf Deutsch. Bitte das Logfile anhängen ([wo es liegt](ANLEITUNG.md#-wo-die-dateien-liegen)) und sagen, was du gemacht hast und was passiert ist.
