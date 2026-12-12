// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only
//
// Languages. The page and the program write English source texts; T()
// gives them in the chosen language. Texts in the page are marked with
// data-t (content) and data-t-title. Arguments are written {name}.
// TestEveryTextIsTranslated checks that every text has its German line.
"use strict";

const I18N = (() => {
  const LANGS = ["en", "de"];

  /* german begin */
  const DE = {
    "Downloading {what}": "Lade {what}",
    "Stop": "Anhalten",
    "Remove": "Entfernen",
    "Do again": "Nochmal machen",
    "watched folder": "überwachter Ordner",
    "in English": "auf Englisch",
    "in {t}": "in {t}",
    "Show": "Zeigen",
    "Needed once: {what}, together {size}. It is downloaded by itself with the first video, or now.": "Einmal nötig: {what}, zusammen {size}. Das kommt von selbst mit dem ersten Video, oder gleich jetzt.",
    "Watched folder: {f}": "Überwachter Ordner: {f}",
    "Watched folder: off": "Überwachter Ordner: aus",
    "Results: .srt files": "Ergebnis: .srt-Dateien",
    "Results: .srt and {c}": "Ergebnis: .srt und {c}",
    "next to the video": "neben dem Video",
    "Quit SuperSubtitler-v2?": "SuperSubtitler-v2 beenden?",
    "A video is being worked on; it stops and has to start again next time.": "Gerade wird ein Video bearbeitet. Es bricht ab und fängt beim nächsten Mal von vorne an.",
    "The page stops working until the program is started again.": "Die Seite geht dann nicht mehr, bis das Programm wieder gestartet wird.",
    "Quit": "Beenden",
    "SuperSubtitler-v2 has ended.": "SuperSubtitler-v2 ist beendet.",
    "You can close this page.": "Du kannst diese Seite schließen.",
    "Getting the speech engine ready": "Mache die Sprach-Engine bereit",
    "Listening to track {n} of {m}": "Höre Spur {n} von {m} an",
    "Reading the sound of track {a}": "Lese den Ton von Spur {a}",
    "Writing down track {a} ({lang})": "Schreibe Spur {a} mit ({lang})",
    "Writing the video with the subtitles": "Schreibe das Video mit den Untertiteln",
    "Done": "Fertig",
    "Waiting": "Wartet",
    "Working": "Läuft",
    "Had subtitles": "Hatte schon Untertitel",
    "Failed": "Fehlgeschlagen",
    "Stopped": "Angehalten",
    "Cancel": "Abbrechen",
    "standard: {v}": "Standard: {v}",
    "empty": "leer",
    "Save": "Speichern",
    "Saved. The new port counts from the next start.": "Gespeichert. Der neue Port gilt ab dem nächsten Start.",
    "Saved.": "Gespeichert.",
    "Settings": "Einstellungen",
    "Kept in {file}; the command line uses the same settings.": "Gespeichert in {file}. Die Kommandozeile nutzt dieselben Einstellungen.",
    "General": "Allgemein",
    "Results": "Ergebnis",
    "Speech": "Sprache",
    "Subtitle layout": "Untertitel-Aufbau",
    "Advanced": "Fortgeschritten",
    "Like the system": "Wie das System",
    "English": "English",
    "Deutsch": "Deutsch",
    "fast (small, 260 MB)": "schnell (small, 260 MB)",
    "balanced (large-v3-turbo, 870 MB)": "ausgewogen (large-v3-turbo, 870 MB)",
    "best (large-v3, 1.1 GB, translates)": "beste (large-v3, 1,1 GB, übersetzt)",
    "MKV (keeps every track)": "MKV (behält jede Spur)",
    "MP4 (plays everywhere)": "MP4 (läuft überall)",
    "Folder": "Ordner",
    "Find out by itself": "Selbst erkennen",
    "As in the settings": "Wie in den Einstellungen",
    "Choose audio tracks …": "Tonspuren auswählen …",
    "Start": "Starten",
    "Nothing chosen yet": "Noch nichts ausgewählt",
    "{n} chosen": "{n} ausgewählt",
    "has subtitles": "hat Untertitel",
    "Home": "Persönlicher Ordner",
    "One folder up": "Einen Ordner hoch",
    "No videos and no folders here.": "Hier sind keine Videos und keine Ordner.",
    "Choose this whole folder": "Diesen ganzen Ordner nehmen",
    "Every video in this folder and the folders inside it is taken.": "Jedes Video in diesem Ordner und den Ordnern darin wird genommen.",
    "All videos here": "Alle Videos hier",
    "Listening to every audio track …": "Höre jede Tonspur an …",
    "heard: {lang} ({p} %)": "gehört: {lang} ({p} %)",
    "Track {n}": "Spur {n}",
    "Commentary or audio description: not taken by itself.": "Kommentar oder Hörfilm: wird nicht von selbst genommen.",
    "Ticked: the best track of every language. Untick or tick as you like.": "Angehakt ist die beste Spur jeder Sprache. Hak an oder ab, wie du willst.",
    "1 video in the queue": "1 Video in der Warteschlange",
    "{n} videos in the queue": "{n} Videos in der Warteschlange",
    "Add videos": "Videos hinzufügen",
    "Open": "Öffnen",
    "Language spoken": "Gesprochene Sprache",
    "Speech model": "Sprachmodell",
    "Subtitles in English": "Untertitel auf Englisch",
    "Translated by the speech model, whatever language is spoken.": "Das Sprachmodell übersetzt, egal welche Sprache gesprochen wird.",
    "Again, even when subtitles are there": "Nochmal, auch wenn schon Untertitel da sind",
    "Blue": "Blau",
    "Teal": "Petrol",
    "Green": "Grün",
    "Violet": "Violett",
    "Pink": "Pink",
    "Red": "Rot",
    "Orange": "Orange",
    "Grey": "Grau",
    "Size of the page": "Größe der Seite",
    "A colour of your own": "Eigene Farbe",
    "Back to the standard": "Zurück zum Standard",
    "Appearance": "Darstellung",
    "Larger or smaller, as it suits this screen.": "Größer oder kleiner, wie es zu diesem Bildschirm passt.",
    "Accent colour": "Akzentfarbe",
    "Look": "Aussehen",
    "Light": "Hell",
    "Dark": "Dunkel",
    "Black": "Schwarz",
    "Top bar": "Obere Leiste",
    "In the accent colour": "In der Akzentfarbe",
    "Corners": "Ecken",
    "Round": "Rund",
    "Slightly round": "Leicht rund",
    "Square": "Eckig",
    "Kept in this browser.": "Wird in diesem Browser gespeichert.",
    "Subtitles for your videos, by itself": "Untertitel für deine Videos, von selbst",
    "First use: the speech engine comes once": "Erster Start: Die Sprach-Engine kommt einmal",
    "From the tested copies of SuperSubtitler-v2; every file is checked. Afterwards the program works without the internet.": "Aus den geprüften Kopien von SuperSubtitler-v2, jede Datei wird kontrolliert. Danach läuft das Programm ohne Internet.",
    "Download now": "Jetzt laden",
    "Subtitles for your videos": "Untertitel für deine Videos",
    "Choose videos or whole folders. The program listens to every audio track, finds its language and writes the subtitles: as .srt files and, if you like, right into a copy of the video.": "Wähl Videos oder ganze Ordner. Das Programm hört jede Tonspur an, erkennt ihre Sprache und schreibt die Untertitel: als .srt-Dateien und wenn du willst direkt in eine Kopie des Videos.",
    "Choose videos": "Videos auswählen",
    "Queue": "Warteschlange",
    "Remove finished ones": "Fertige entfernen",
    "Quit the program": "Programm beenden",
    "Language of the page": "Sprache der Seite",
    "Use the graphics card": "Grafikkarte nutzen",
    "Processor cores": "Prozessorkerne",
    "Video format": "Videoformat",
    "Only subtitle files": "Nur Untertitel-Dateien",
    "Folder for the results": "Ordner für die Ergebnisse",
    "Watched folder": "Überwachter Ordner",
    "Silence filter": "Stillefilter",
    "Speech detection": "Spracherkennung",
    "Sound around speech (ms)": "Ton rund um die Sprache (ms)",
    "Guesses per word": "Versuche pro Wort",
    "Words the engine should know": "Wörter, die die Engine kennen soll",
    "Characters per line": "Zeichen pro Zeile",
    "Lines per subtitle": "Zeilen pro Untertitel",
    "Reading speed (characters per second)": "Lesetempo (Zeichen pro Sekunde)",
    "Shortest showing time (ms)": "Kürzeste Anzeigezeit (ms)",
    "Longest showing time (ms)": "Längste Anzeigezeit (ms)",
    "Pause between subtitles (ms)": "Pause zwischen Untertiteln (ms)",
    "New subtitle after a pause of (ms)": "Neuer Untertitel nach einer Pause von (ms)",
    "Port of the web page": "Port der Webseite",
    "Open the browser at the start": "Browser beim Start öffnen",
    "Check downloaded files": "Geladene Dateien prüfen",
    "Newest files instead of tested ones": "Neueste Dateien statt geprüfter",
    "Own speech engine": "Eigene Sprach-Engine",
    "Own FFmpeg": "Eigenes FFmpeg",
    "Language of the web page and messages: auto (the system's), en or de.": "Sprache der Webseite und der Meldungen: auto (die des Systems), en oder de.",
    "Speech model: fast (small, 260 MB), balanced (large-v3-turbo, 870 MB) or best (large-v3, 1.1 GB, also translates into English). Or the path of an own ggml model file.": "Sprachmodell: fast (small, 260 MB), balanced (large-v3-turbo, 870 MB) oder best (large-v3, 1,1 GB, übersetzt auch ins Englische). Oder der Pfad einer eigenen ggml-Modelldatei.",
    "Use a graphics card when there is one (any card with a Vulkan driver: NVIDIA, AMD, Intel). false: the processor only.": "Eine Grafikkarte nutzen, wenn eine da ist (jede Karte mit Vulkan-Treiber: NVIDIA, AMD, Intel). Aus: nur der Prozessor.",
    "Processor cores for the speech engine (0 = all of them, 1 to 256).": "Prozessorkerne für die Sprach-Engine (0 = alle, 1 bis 256).",
    "The video with subtitles: mkv (keeps every track) or mp4 (plays on more TVs and phones; becomes mkv when a track does not fit, with the reason).": "Das Video mit Untertiteln: mkv (behält jede Spur) oder mp4 (läuft auf mehr Fernsehern und Handys; wird mkv, wenn eine Spur nicht passt, mit Begründung).",
    "true: only the .srt files, no video with the subtitles inside.": "An: nur die .srt-Dateien, kein Video mit den Untertiteln drin.",
    "Folder for the results. Empty: next to the video.": "Ordner für die Ergebnisse. Leer: neben dem Video.",
    "Watched folder: every video that lands there (also in folders inside it) gets subtitles by itself while the program runs. Empty: off.": "Überwachter Ordner: Jedes Video, das dort landet (auch in Ordnern darin), bekommt von selbst Untertitel, solange das Programm läuft. Leer: aus.",
    "Silence filter: subtitles only while someone speaks, nothing made up in music or silence (true or false).": "Stillefilter: Untertitel nur, wenn jemand spricht, nichts Erfundenes in Musik oder Stille.",
    "How sure the silence filter must be that it hears speech (0.1 to 0.9; lower finds quiet speech, higher ignores more noise).": "Wie sicher der Stillefilter sein muss, dass er Sprache hört (0.1 bis 0.9; niedriger findet leise Sprache, höher ignoriert mehr Geräusche).",
    "Milliseconds of sound kept before and after speech (0 to 2000).": "Millisekunden Ton, die vor und nach der Sprache bleiben (0 bis 2000).",
    "How many guesses the engine weighs per word (1 to 10; more is a little better and slower).": "Wie viele Versuche die Engine pro Wort abwägt (1 bis 10; mehr ist etwas besser und langsamer).",
    "Words the engine should know: names, places, terms (optional).": "Wörter, die die Engine kennen soll: Namen, Orte, Begriffe (freiwillig).",
    "Longest line of a subtitle in characters (20 to 80).": "Längste Zeile eines Untertitels in Zeichen (20 bis 80).",
    "Lines per subtitle (1 to 3).": "Zeilen pro Untertitel (1 bis 3).",
    "Reading speed: characters per second at most (5 to 40); a subtitle stays longer when it is faster.": "Lesetempo: höchstens so viele Zeichen pro Sekunde (5 bis 40); ein Untertitel bleibt länger stehen, wenn er schneller wäre.",
    "Shortest time a subtitle is shown, in milliseconds (200 to 5000).": "Kürzeste Zeit, die ein Untertitel steht, in Millisekunden (200 bis 5000).",
    "Longest time a subtitle is shown, in milliseconds (1000 to 20000).": "Längste Zeit, die ein Untertitel steht, in Millisekunden (1000 bis 20000).",
    "Pause between two subtitles against flicker, in milliseconds (0 to 1000).": "Pause zwischen zwei Untertiteln gegen Flackern, in Millisekunden (0 bis 1000).",
    "A pause in speech this long starts a new subtitle, in milliseconds (100 to 5000).": "Eine Sprechpause dieser Länge beginnt einen neuen Untertitel, in Millisekunden (100 bis 5000).",
    "Port of the web page on this computer (1024 to 65535). It listens on 127.0.0.1 only, never on the network.": "Port der Webseite auf diesem Computer (1024 bis 65535). Sie hört nur auf 127.0.0.1, nie im Netzwerk.",
    "Open the web page in the browser when the program starts (true or false).": "Die Webseite beim Start des Programms im Browser öffnen.",
    "Use downloaded and hand-placed files only when size and SHA-256 match the built-in list (true). false: take any file of the right name, for own versions.": "Geladene und von Hand abgelegte Dateien nur nehmen, wenn Größe und SHA-256 zur eingebauten Liste passen. Aus: jede Datei mit dem richtigen Namen, für eigene Versionen.",
    "true: download the newest FFmpeg and speech models from their original source instead of the tested, pinned ones (not checked).": "An: das neueste FFmpeg und die neuesten Sprachmodelle von der Originalquelle laden statt der geprüften (ungeprüft).",
    "Path of an own ssv2-engine. Empty: the built-in one.": "Pfad einer eigenen ssv2-engine. Leer: die eingebaute.",
    "Path of an own ffmpeg (ffprobe next to it), or system for the one installed on this computer. Empty: the built-in one.": "Pfad eines eigenen ffmpeg (ffprobe daneben), oder system für das auf diesem Computer installierte. Leer: das eingebaute.",
    "The watched folder is not there": "Den überwachten Ordner gibt es nicht",
    "The watched folder is a file, not a folder": "Der überwachte Ordner ist eine Datei, kein Ordner",
    "Something went wrong.": "Da ist etwas schiefgegangen.",
    "The program does not answer.": "Das Programm antwortet nicht.",
    "Check that SuperSubtitler-v2 is still running, or start it again.": "Schau, ob SuperSubtitler-v2 noch läuft, oder starte es neu.",
    "The program was started again.": "Das Programm wurde neu gestartet.",
    "Open the page with the link the program shows, or start it again from the menu.": "Öffne die Seite mit dem Link, den das Programm zeigt, oder starte es neu aus dem Menü.",
    "The log file has the details.": "Die Einzelheiten stehen in der Logdatei.",
    "No video or audio file found in what was chosen": "In der Auswahl ist keine Video- oder Audiodatei",
    "Choose video files (mkv, mp4, avi ...) or folders that hold them.": "Wähl Videodateien (mkv, mp4, avi ...) oder Ordner, in denen welche liegen.",
    "Working …": "Läuft …",
    "speech engine": "Sprach-Engine",
    "Check that it is there and that you may read it.": "Prüf, ob es ihn gibt und ob du ihn lesen darfst.",
    "A drive of another program (CryptBridge-v2, rclone, sshfs) can only be read by the user who connected it, not even by root. Start SuperSubtitler-v2 as that user.": "Ein Laufwerk eines anderen Programms (CryptBridge-v2, rclone, sshfs) kann nur der Benutzer lesen, der es verbunden hat, nicht mal root. Starte SuperSubtitler-v2 als dieser Benutzer.",
    "for {t}": "seit {t}",
    "Open in another browser": "In anderem Browser öffnen",
    "Copy": "Kopieren",
    "Copied. Paste it into the other browser.": "Kopiert. Füge es im anderen Browser ein.",
    "Paste this address into any browser on this computer. Keep it to yourself: whoever has it can use the program.": "Füge diese Adresse in einen beliebigen Browser auf diesem Computer ein. Gib sie nicht weiter: Wer sie hat, kann das Programm bedienen.",
    "Subtitles in the new video": "Untertitel in der neuen Videodatei",
    "Also subtitles in": "Auch Untertitel in",
    "translator": "Übersetzer",
    "Translate existing subtitles …": "Vorhandene Untertitel übersetzen …",
    "No: hear the sound and write down what is said": "Nein: den Ton anhören und aufschreiben, was gesagt wird",
    "unknown language": "unbekannte Sprache",
    "forced": "erzwungen",
    "Subtitle track {n}": "Untertitelspur {n}",
    "Pictures ({codec}), cannot be translated": "Bilder ({codec}), nicht übersetzbar",
    "File": "Datei",
    "This video has no subtitles, and there is no .srt file next to it.": "Dieses Video hat keine Untertitel, und daneben liegt keine .srt-Datei.",
    "The chosen subtitles are translated into the languages of 'Also subtitles in', with their times as they are. No sound is heard, so it is quick.": "Die gewählten Untertitel werden in die Sprachen von 'Auch Untertitel in' übersetzt, mit ihren Zeiten wie sie sind. Der Ton wird nicht angehört, deshalb geht es schnell.",
    "Getting FFmpeg ready": "FFmpeg wird vorbereitet",
    "Reading subtitle track {n}": "Lese Untertitelspur {n}",
    "from subtitles": "aus Untertiteln",
    "music": "Musik",
    "Music or concert: subtitle the singing too": "Musik oder Konzert: auch den Gesang untertiteln",
    "The silence filter is off for this file, so sung text is heard too. Takes a bit longer.": "Der Stillefilter ist für diese Datei aus, so wird auch gesungener Text gehört. Dauert etwas länger.",
    "all, new or de,en": "all, new oder de,en",
    "all: the old and the new ones; new: only the new ones; or languages like de,en. Audio tracks always stay.": "all: alte und neue; new: nur die neuen; oder Sprachen wie de,en. Tonspuren bleiben immer.",
    "Prefilled from the settings; a change here counts for these videos only.": "Aus den Einstellungen übernommen; eine Änderung hier gilt nur für diese Videos.",
    "Also subtitles in these languages, translated from what is spoken (like de, or de,fr). Empty: only the spoken language. A language that is spoken in the file already is not translated. Needs the translator (MADLAD-400, 1.8 GB, downloaded once); on 4 processor cores it takes about a quarter of the film's length, a graphics card is much faster.": "Zusätzlich Untertitel in diesen Sprachen, übersetzt aus dem Gesprochenen (z. B. de oder de,fr). Leer: nur die gesprochene Sprache. Eine Sprache, die in der Datei schon gesprochen wird, wird nicht übersetzt. Braucht den Übersetzer (MADLAD-400, 1,8 GB, einmal geladen); mit 4 Prozessorkernen dauert das etwa ein Viertel der Filmlänge, mit Grafikkarte viel schneller.",
    "e.g. de or de,fr": "z. B. de oder de,fr",
    "Translated from what is spoken (MADLAD-400). Empty: only the spoken language.": "Übersetzt aus dem Gesprochenen (MADLAD-400). Leer: nur die gesprochene Sprache.",
    "also {langs}": "auch {langs}",
    "Getting the translator ready": "Übersetzer wird vorbereitet",
    "Translating the subtitles into {lang}": "Übersetze die Untertitel ins {lang}",
    "Which subtitle tracks the new video gets: all (those of the original and the new ones), new (only the new ones), or languages like de,en (old and new ones of these languages only). Audio tracks always stay as they are.": "Welche Untertitelspuren die neue Videodatei bekommt: all (die des Originals und die neuen), new (nur die neuen) oder Sprachen wie de,en (alte und neue nur in diesen Sprachen). Die Tonspuren bleiben immer, wie sie sind.",
    "Stopping …": "Halte an …",
    "Unpacking {what} …": "Entpacke {what} …",
    "Checking the files of the speech engine …": "Prüfe die Dateien der Sprach-Engine …",
    "Made by SuperSubtitler-v2, it is not worked on again.": "Von SuperSubtitler-v2 gemacht, wird nicht nochmal bearbeitet.",
    "already has subtitles": "hat schon Untertitel",
    "Listening to track {n} of {m} …": "Höre Spur {n} von {m} an …",
    "Getting the speech engine ready …": "Mache die Sprach-Engine bereit …",
    "Stopped. The tracks are chosen by themselves when the video is worked on.": "Angehalten. Die Spuren werden beim Bearbeiten von selbst gewählt.",
    "Stopped.": "Angehalten.",
    "Update": "Update",
    "Version {new} is available (you have {cur}).": "Version {new} ist da (du hast {cur}).",
    "This is a version built by hand; it is not updated.": "Das ist eine selbst gebaute Version, sie wird nicht aktualisiert.",
    "You have the newest version ({v}).": "Du hast die neueste Version ({v}).",
    "Looking for the newest version …": "Suche die neueste Version …",
    "Looking for the newest version": "Suche die neueste Version",
    "Close": "Schließen",
    "What is new (release notes)": "Was ist neu (Release Notes)",
    "The new version is downloaded, checked and started by itself. The page loads again when it is there; it takes about a minute.": "Die neue Version wird geladen, geprüft und von selbst gestartet. Die Seite lädt neu, sobald sie da ist, das dauert etwa eine Minute.",
    "Install version {v}": "Version {v} installieren",
    "Downloading the new version": "Lade die neue Version",
    "Checking the new version": "Prüfe die neue Version",
    "Starting the new version": "Starte die neue Version",
    "The new version does not answer.": "Die neue Version antwortet nicht.",
    "Start SuperSubtitler-v2 again from the menu; the new version is installed.": "Starte SuperSubtitler-v2 nochmal aus dem Menü, die neue Version ist installiert.",
    "GitHub cannot be reached right now": "GitHub ist gerade nicht erreichbar",
    "Try again in a moment.": "Versuch es gleich nochmal.",
    "Videos are being worked on": "Es werden gerade Videos bearbeitet",
    "Update when the queue is done, or stop it first.": "Aktualisiere, wenn die Warteschlange fertig ist, oder halte sie vorher an.",
    "Your version stays as it is. Try again later.": "Deine Version bleibt, wie sie ist. Versuch es später nochmal.",
    "The newest release has no file for this computer": "Die neueste Version hat keine Datei für diesen Computer",
    "Download it from GitHub by hand.": "Lade sie von Hand bei GitHub.",
    "The checksum of the new version is missing": "Die Prüfsumme der neuen Version fehlt",
    "Nothing was changed.": "Es wurde nichts geändert.",
    "The downloaded file is not the one of the release (checksum)": "Die geladene Datei ist nicht die der Version (Prüfsumme)",
    "Nothing was changed. Try again later.": "Es wurde nichts geändert. Versuch es später nochmal.",
  };
  /* german end */

  // Beginnings of texts the program puts together (a name follows).
  const DE_START = [["The update did not work: ", "Das Update hat nicht geklappt: "], ["speech model ", "Sprachmodell "], ["speech engine ", "Sprach-Engine "], ["translation model ", "Übersetzungsmodell "], ["translator ", "Übersetzer "]];

  const TABLES = { de: DE };
  let current = LANGS.includes(document.documentElement.lang) ? document.documentElement.lang : "en";

  function T(text, args) {
    const table = TABLES[current];
    let out = table && table[text];
    if (!out && current === "de" && typeof text === "string") {
      const s = DE_START.find(([en]) => text.startsWith(en));
      out = s ? s[1] + text.slice(s[0].length) : text;
    }
    out = out || text;
    if (args) out = out.replace(/\{(\w+)\}/g, (m, k) => (k in args ? String(args[k]) : m));
    return out;
  }

  // Puts the texts of the page in the chosen language. The English source
  // stays in a data attribute, so switching back and forth works.
  function apply() {
    document.querySelectorAll("[data-t]").forEach((e) => {
      if (!e.dataset.tSource) e.dataset.tSource = e.textContent.trim();
      e.textContent = T(e.dataset.tSource);
    });
    document.querySelectorAll("[data-t-title]").forEach((e) => {
      e.title = T(e.dataset.tTitle);
      e.setAttribute("aria-label", e.title);
    });
    document.querySelectorAll("[data-lang]").forEach((b) => b.classList.toggle("active", b.dataset.lang === current));
  }

  function set(lang) {
    if (!LANGS.includes(lang)) return;
    current = lang;
    document.documentElement.lang = lang;
    document.cookie = "ssv2_lang=" + lang + "; path=/; max-age=34560000; samesite=strict";
    apply();
  }

  window.T = T;
  return { lang: () => current, set, apply };
})();
