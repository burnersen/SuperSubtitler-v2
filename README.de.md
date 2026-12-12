<div align="center">

[English](README.md) · **Deutsch**

# SuperSubtitler-v2

### Video rein, saubere Untertitel raus. Unter Windows und Linux, zu Hause oder auf dem Server.

**Automatische Untertitel mit whisper.cpp, auf dem Prozessor oder jeder Grafikkarte, und Übersetzung in andere Sprachen.** Eine Datei, nichts zu installieren.

[![CI](https://github.com/burnersen/SuperSubtitler-v2/actions/workflows/ci.yml/badge.svg)](https://github.com/burnersen/SuperSubtitler-v2/actions/workflows/ci.yml)
[![Windows x64 | ARM64](https://img.shields.io/badge/Windows-10%2F11%20x64%20%7C%20ARM64-0078D6?logo=windows)](#-voraussetzungen)
[![Linux](https://img.shields.io/badge/Linux-x86__64%20%7C%20ARM64-FCC624?logo=linux&logoColor=black)](#-voraussetzungen)
[![Made with Go](https://img.shields.io/badge/Made%20with-Go-00ADD8?logo=go)](#-selbst-bauen)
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

## ✨ Was es kann

- **Jede Tonspur, jede Sprache:** es hört jede Spur an, erkennt die gesprochene Sprache (auch wenn die Datei etwas anderes behauptet) und schreibt Untertitel für die beste Spur jeder Sprache. Kommentar- und Audiodeskriptions-Spuren lässt es von selbst weg.
- **Findet die Stimmen:** bei 5.1 und 7.1 sitzen die Stimmen auf dem Center-Kanal, den nimmt es. Sind die Kanäle vertauscht, hört es sie einzeln an und nimmt den mit den Stimmen.
- **Exaktes Timing:** die Untertitel erscheinen, wenn gesprochen wird, auf das Wort genau, auch ganz am Anfang des Films.
- **Untertitel in deiner Sprache:** es übersetzt auch in andere Sprachen, zum Beispiel deutsche Untertitel für einen englischen Film (`-to:de`, oder "Auch Untertitel in" auf der Seite, z. B. `de,ru`). Der Übersetzer (MADLAD-400 von Google, etwa 400 Sprachen) wird nur geladen, wenn du ihn nutzt.
- **Vorhandene Untertitel übersetzen:** ein Video, das schon gute Untertitel hat (eine Spur oder eine `.srt` daneben), bekommt sie in anderen Sprachen, Zeile für Zeile mit denselben Zeiten, ohne den Ton zu hören ("Vorhandene Untertitel übersetzen" auf der Seite, oder `-fromsub`).
- **Andere Sprachen mitten in der Spur:** ein englisches Lied oder eine russische Szene in einem deutschen Film wird in seiner Sprache erkannt und für die deutschen Untertitel ins Deutsche übersetzt.
- **Musik und Konzerte:** mit "Musik oder Konzert" (oder `-music`) bekommt auch der gesungene Text Untertitel, auch ein Lied in einer anderen Sprache.
- **Originalspur:** kommt eine andere Sprache vor (ein englisches Lied in einer deutschen Show), bekommst du die Spur in ihrer Sprache (das Lied übersetzt) und eine Spur "Original" mit allem, wie es gesagt oder gesungen wurde, jede Stelle in ihrer Sprache (`name.original.srt`). Mit "Auch Untertitel in" kommen ganze Spuren in deinen Sprachen dazu, zum Beispiel Original, Deutsch und Englisch.
- **Du wählst die Untertitelspuren:** die alten Untertitel des Videos behalten, nur die neuen, oder nur bestimmte Sprachen. Tonspuren bleiben immer.
- **Saubere Untertitel:** ein Stillefilter verhindert Erfundenes in Musik und Pausen, ein Reiniger entfernt typische Reste ("Untertitel von …", Sendernamen). Seine Wörter bearbeitest du unter Einstellungen > Wörter aussortieren, und "Alte Liste übernehmen" liest die Liste von SuperSubtitler 1 ein.
- **MKV oder MP4:** eine Kopie des Videos mit allen Spuren und den neuen Untertiteln, mit gesetzter Sprache. Oder nur die `.srt`-Dateien.
- **Überwachter Ordner:** jedes Video, das in einem Ordner deiner Wahl landet, bekommt von selbst Untertitel.
- **Auch Aufnahmen:** alles mit Ton geht, nicht nur Videos: Sprachmemos vom Handy (`.m4a`), `.mp3`, `.wav`, `.flac`, `.ogg`, `.opus`, `.aiff`, `.caf`, `.amr` und mehr. Eine Aufnahme bekommt ihre `.srt` und eine `.txt` mit dem reinen Text in Absätzen, jeder mit der Zeit, zu der er beginnt.
- **Dateien wählen, wie du willst:** das Dateifenster deines Systems (Windows Explorer, das Dateifenster des Linux-Desktops) mit mehreren Dateien auf einmal (sie stehen dann in einer schlichten Liste: einzeln mit × raus, weitere dazu oder Liste leeren), die Ordnerliste der Seite, wo es kein Dateifenster gibt, oder Dateien und Ordner aus dem Dateimanager auf die Seite ziehen. Hereingezogene Dateien werden erst zum Programm kopiert (der Browser verrät nicht, wo sie liegen); ihre Ergebnisse kommen in den Ergebnis-Ordner der Einstellungen, sonst nach `Dokumente/SuperSubtitler-v2`.
- **Die Warteschlange geht weiter:** nach einem Neustart des Programms oder des Computers machen die wartenden Videos von selbst weiter. Ein Ton (und eine Meldung des Browsers, wenn die Seite im Hintergrund ist) sagt, wenn ein Video fertig ist.
- **Prozessor oder Grafikkarte:** läuft auf jedem Prozessor; jede Grafikkarte mit Vulkan-Treiber (NVIDIA, AMD, Intel) macht es viel schneller.
- **Deine Dateien sind sicher:** das Video wird nie verändert, Ergebnisse landen daneben. Nichts wird hochgeladen, die Seite läuft nur auf diesem Rechner.

## 🖥️ Die Seite

<p align="center"><img src="docs/screenshots/settings-de.png" alt="Einstellungen: fertige Untertitel-Vorlagen mit Live-Beispiel, Schieberegler statt Zahlen" width="760"></p>

Alles wird angeklickt, keine Kürzel zum Eintippen. Die Einstellungen haben Schalter, Knöpfe und Schieberegler mit Worten an den Enden, Ordner wählst du im Dateifenster, und der Untertitel-Aufbau hat fertige Vorlagen mit Live-Beispiel. Eine Warteschlange mit dem Fortschritt jedes Videos, ein Ordner-Browser, die Auswahl der Tonspuren, jede Einstellung mit Erklärung, auf Deutsch oder Englisch. Alles, was läuft, lässt sich anhalten. Unter **Darstellung** wählst du Größe, hell, dunkel oder schwarz, eine Akzentfarbe und die Ecken.

Die Seite lauscht nur auf `127.0.0.1`, nie im Netzwerk. **Anderer Browser** auf demselben Rechner: unten auf der Seite "In anderem Browser öffnen" drücken und die Adresse dort einfügen, oder `SuperSubtitler-v2 link` ausführen (die Adresse enthält einen Schlüssel, ohne ihn sagt die Seite "verboten").

**Auf einem Server** wie zu Hause: per Remote Desktop anmelden (z. B. xrdp), einmal `supersubtitler-v2-linux-x86_64 install` und aus dem Startmenü starten. Ohne Desktop: die Kommandozeile unten, oder ein SSH-Tunnel: `ssh -L 47830:127.0.0.1:47830 dein-server`. Eigener Port (47830) und eigene Ordner, es verträgt sich mit anderen Programmen.

## 🚀 Kommandozeile

```
SuperSubtitler-v2                     die Webseite (auch: serve)
SuperSubtitler-v2 [flags] FILE|FOLDER...
SuperSubtitler-v2 setup               alles jetzt herunterladen (danach geht es offline)
SuperSubtitler-v2 install             ins Startmenü und auf den Desktop (für deinen Benutzer, ohne Admin)
SuperSubtitler-v2 link                die Adresse der laufenden Seite, für einen anderen Browser
SuperSubtitler-v2 uninstall           wieder entfernen (Einstellungen und Modelle bleiben)
```

| Schalter | Was er macht |
|---|---|
| `-lang:de` | Die gesprochene Sprache (überspringt die Erkennung) |
| `-to:de` | Auch Untertitel in diesen Sprachen, übersetzt (`-to:de,ru`; `-to:none` für keine) |
| `-fromsub:2` | Die Untertitelspur 2 des Videos übersetzen (oder eine `.srt`-Datei: `-fromsub:film.en.srt`), statt den Ton zu hören; braucht `-to` |
| `-music` | Musik oder Konzert: der Stillefilter ist aus, so wird auch gesungener Text gehört |
| `-translate` | Untertitel auf Englisch, egal was gesprochen wird (durch das Sprachmodell) |
| `-track:1,3` | Nur diese Tonspuren (ab 1 gezählt) |
| `-channel:2` | Nur dieser Kanal der Spur (ab 0 gezählt) |
| `-model:best` | `fast`, `balanced` (Standard) oder `best` |
| `-mp4`, `-mkv` | Format des Videos mit Untertiteln |
| `-srtonly` | Nur die `.srt`-Dateien |
| `-out:ORDNER` | Ergebnisse in diesen Ordner |
| `-force` | Nochmal, auch wenn schon Untertitel da sind |
| `-cpu` | Nur der Prozessor, keine Grafikkarte |
| `-nowait` | Kein "Enter drücken" am Ende (Skripte) |
| `-version` | Version anzeigen |
| `-debug` | Mehr Details ins Logfile |

Exit-Codes: `0` alles erledigt, `1` etwas ging schief (die Meldung sagt, was zu tun ist), `2` falscher Aufruf, `3` vom Benutzer abgebrochen.

## 🧠 Sprachmodelle

| Einstellung | Modell | Größe | |
|---|---|---|---|
| `fast` | whisper small | 260 MB | schnell, gut bei klarer Sprache |
| `balanced` | whisper large-v3-turbo | 870 MB | der Standard: fast so gut wie das beste, viel schneller |
| `best` | whisper large-v3 | 1,1 GB | am genauesten; übersetzt auch selbst ins Englische |

Für Übersetzungen in andere Sprachen kommt MADLAD-400 dazu (1,8 GB, nur bei Bedarf). Jede Datei ist in [`internal/runtime/runtime.json`](internal/runtime/runtime.json) mit Größe und SHA-256 festgelegt und kommt zuerst aus dem Release [`runtime`](https://github.com/burnersen/SuperSubtitler-v2/releases/tag/runtime) dieses Repositorys, dann von der Originalquelle. Du kannst die Dateien auch selbst nach `runtime/downloads` legen (Rechner ohne Internet).

## ⚙️ Einstellungen

Alle Einstellungen findest du auf der Seite unter **Einstellungen**. Sie stehen in einer Einstellungsdatei, die auch die Kommandozeile liest. Ein ungültiger Wert wird gemeldet und der Standard genommen.

| Einstellung | Standard | Bedeutung |
|---|---|---|
| `uiLanguage` | `auto` | Sprache der Webseite und der Meldungen: auto (die des Systems), en oder de. |
| `model` | `balanced` | Sprachmodell: fast (small, 260 MB), balanced (large-v3-turbo, 870 MB) oder best (large-v3, 1,1 GB, übersetzt auch ins Englische). Oder der Pfad einer eigenen ggml-Modelldatei. |
| `gpu` | `true` | Eine Grafikkarte nutzen, wenn eine da ist (jede Karte mit Vulkan-Treiber: NVIDIA, AMD, Intel). Aus: nur der Prozessor. |
| `threads` | `0` | Prozessorkerne für die Sprach-Engine (0 = alle, 1 bis 256). |
| `container` | `mkv` | Das Video mit Untertiteln: mkv (behält jede Spur) oder mp4 (läuft auf mehr Fernsehern und Handys; wird mkv, wenn eine Spur nicht passt, mit Begründung). |
| `srtOnly` | `false` | An: nur die .srt-Dateien, kein Video mit den Untertiteln drin. |
| `keepSubtitles` | `all` | Welche Untertitelspuren die neue Videodatei bekommt: all (die des Originals und die neuen), new (nur die neuen) oder Sprachen wie de,en (alte und neue nur in diesen Sprachen). Die Tonspuren bleiben immer, wie sie sind. |
| `translateTo` | `en` | Zusätzlich Untertitel in diesen Sprachen, übersetzt aus dem Gesprochenen (z. B. de oder de,fr). Leer: nur die gesprochene Sprache. Eine Sprache, die in der Datei schon gesprochen wird, wird nicht übersetzt. Braucht den Übersetzer (MADLAD-400, 1,8 GB, einmal geladen); mit 4 Prozessorkernen dauert das etwa ein Viertel der Filmlänge, mit Grafikkarte viel schneller. |
| `outputFolder` | `` | Ordner für die Ergebnisse. Leer: neben dem Video. |
| `watchFolder` | `` | Überwachter Ordner: Jedes Video, das dort landet (auch in Ordnern darin), bekommt von selbst Untertitel, solange das Programm läuft. Leer: aus. |
| `silenceFilter` | `true` | Stillefilter: Untertitel nur, wenn jemand spricht, nichts Erfundenes in Musik oder Stille. |
| `silenceThreshold` | `0.5` | Wie sicher der Stillefilter sein muss, dass er Sprache hört (0.1 bis 0.9; niedriger findet leise Sprache, höher ignoriert mehr Geräusche). |
| `silencePadMs` | `200` | Millisekunden Ton, die vor und nach der Sprache bleiben (0 bis 2000). |
| `otherLanguages` | `true` | Andere Sprachen: ein Stück in einer anderen Sprache (ein englisches Lied in einem deutschen Film) wird in seiner Sprache aufgeschrieben und in die Sprache der Tonspur übersetzt. |
| `originalTrack` | `true` | Originalspur: kommen Stellen in anderen Sprachen vor, gibt es eine Spur mehr mit allem, wie es gesagt oder gesungen wurde, jede Stelle in ihrer Sprache. |
| `beamSize` | `5` | Wie viele Versuche die Engine pro Wort abwägt (1 bis 10; mehr ist etwas besser und langsamer). |
| `prompt` | `` | Wörter, die die Engine kennen soll: Namen, Orte, Begriffe (freiwillig). |
| `maxCharsPerLine` | `42` | Längste Zeile eines Untertitels in Zeichen (20 bis 80). |
| `maxLines` | `2` | Zeilen pro Untertitel (1 bis 3). |
| `maxCharsPerSecond` | `17` | Lesetempo: höchstens so viele Zeichen pro Sekunde (5 bis 40); ein Untertitel bleibt länger stehen, wenn er schneller wäre. |
| `minDurationMs` | `833` | Kürzeste Zeit, die ein Untertitel steht, in Millisekunden (200 bis 5000). |
| `maxDurationMs` | `7000` | Längste Zeit, die ein Untertitel steht, in Millisekunden (1000 bis 20000). |
| `minGapMs` | `83` | Pause zwischen zwei Untertiteln gegen Flackern, in Millisekunden (0 bis 1000). |
| `newSubtitleAfterMs` | `500` | Eine Sprechpause dieser Länge beginnt einen neuen Untertitel, in Millisekunden (100 bis 5000). |
| `port` | `47830` | Port der Webseite auf diesem Computer (1024 bis 65535). Sie hört nur auf 127.0.0.1, nie im Netzwerk. |
| `openBrowser` | `true` | Die Webseite beim Start des Programms im Browser öffnen. |
| `checkFiles` | `true` | Geladene und von Hand abgelegte Dateien nur nehmen, wenn Größe und SHA-256 zur eingebauten Liste passen. Aus: jede Datei mit dem richtigen Namen, für eigene Versionen. |
| `newestFiles` | `false` | An: das neueste FFmpeg und die neuesten Sprachmodelle von der Originalquelle laden statt der geprüften (ungeprüft). |
| `enginePath` | `` | Pfad einer eigenen ssv2-engine. Leer: die eingebaute. |
| `ffmpegPath` | `` | Pfad eines eigenen ffmpeg (ffprobe daneben), oder system für das auf diesem Computer installierte. Leer: das eingebaute. |

## 📁 Wo die Dateien liegen

| Was | Windows | Linux |
|---|---|---|
| Einstellungen | `%APPDATA%\SuperSubtitler-v2\SuperSubtitler-v2.ini` | `~/.config/supersubtitler-v2/supersubtitler-v2.ini` |
| Reiniger-Liste | `cleaner.txt` neben den Einstellungen | `cleaner.txt` neben den Einstellungen |
| Engine, FFmpeg, Modelle | `%LOCALAPPDATA%\SuperSubtitler-v2\runtime` | `~/.local/state/supersubtitler-v2/runtime` |
| Logfile | `%LOCALAPPDATA%\SuperSubtitler-v2\logs\supersubtitler-v2.log` | `~/.local/state/supersubtitler-v2/supersubtitler-v2.log` |

**Portabel:** eine leere Datei `portable.txt` neben die exe legen, dann bleibt alles in diesem Ordner.

## 💻 Voraussetzungen

Windows 10 oder 11 (x64 oder ARM64), oder Linux (x86_64 oder ARM64) mit glibc 2.35 oder neuer (Ubuntu 22.04, Debian 12 und später). Ein Browser für die Seite. Sonst nichts: kein Python, kein installiertes FFmpeg. Eine Grafikkarte ist freiwillig.

**Windows SmartScreen** warnt eventuell, weil die Dateien noch nicht digital signiert sind. "Weitere Informationen", dann "Trotzdem ausführen". Jedes Release baut GitHub Actions aus diesem Repository, `SHA256SUMS.txt` im Release listet die Prüfsummen.

## 🔧 Selbst bauen

Du brauchst Go (Version in [`go.mod`](go.mod)): `go test ./...` und `go build -o SuperSubtitler-v2.exe .` Engine und Übersetzer bauen die Workflows [Engine](.github/workflows/engine.yml) und [Translator](.github/workflows/translator.yml).

## 📜 Lizenz

GPL-3.0-only, siehe [LICENSE](LICENSE). Kostenlos, privat und im Beruf. Es lädt und nutzt: [whisper.cpp](https://github.com/ggml-org/whisper.cpp) (MIT), die Whisper-Modelle von OpenAI (MIT), [Silero VAD](https://github.com/snakers4/silero-vad) (MIT), [llama.cpp](https://github.com/ggml-org/llama.cpp) (MIT) mit [MADLAD-400](https://huggingface.co/google/madlad400-3b-mt) (Apache 2.0) und [FFmpeg](https://ffmpeg.org) (GPL).

## 💬 Rückmeldung

Fehler gefunden oder eine Idee? [Issue aufmachen](https://github.com/burnersen/SuperSubtitler-v2/issues), gern auf Deutsch. Bitte das Logfile anhängen und sagen, was du gemacht hast und was passiert ist.
