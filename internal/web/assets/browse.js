// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only
//
// "Add videos": a folder browser of this computer (nothing is uploaded,
// the program reads the videos where they are), then the choices to click
// for these videos: what is taken from the video (audio tracks, subtitles
// that are there), what comes out (languages, format, subtitle tracks,
// model) and the extras, with one line that says what will happen.
"use strict";

const Browse = (() => {
  const { h, icon, get, post, errorBox, openDialog, closeDialog, toast } = UI;
  const MODEL = { fast: "Fast", balanced: "Balanced", best: "Best" };
  let lastDir = "";
  try { lastDir = localStorage.getItem("ssv2.dir") || ""; } catch (e) { /* private mode */ }

  // open shows the dialog; pre are files dragged onto the page (drop.js):
  // { dir, paths, results }, chosen at once.
  function open(info, pre) {
    const chosen = new Map(); // path -> name
    const dirs = new Set(); // the chosen paths that are folders (every video in them)
    if (pre) pre.paths.forEach((p) => chosen.set(p, p.split(/[\\/]/).pop()));
    const listBox = h("div", { class: "files" });
    const pathInput = h("input", { type: "text", "aria-label": T("Folder"), spellcheck: "false" });
    const crumbs = h("div", { class: "crumbs" });
    const count = h("span", { class: "muted" });
    const errBox = errorBox(null);
    let current = null;

    const lang = I18N.lang() === "de";
    // What comes out: prefilled from the settings, a change counts for these videos only.
    const want = { lang: "", to: App.translateTo(), keep: App.keepSubtitles(), format: App.format(), model: "", music: false, other: App.other(), original: App.original(), translate: false, force: false };
    const others = h("select", { class: "chip-more", "aria-label": T("Other language") },
      h("option", { value: "", text: T("Other …") }),
      [...info.languages].filter((l) => l.code !== "de" && l.code !== "en")
        .sort((x, y) => Pick.name(info, x.code).localeCompare(Pick.name(info, y.code)))
        .map((l) => h("option", { value: l.code, text: Pick.name(info, l.code) })));
    const spoken = Pick.chips([{ value: "", label: T("Find out by itself") }, { value: "de", label: Pick.name(info, "de") }, { value: "en", label: Pick.name(info, "en") }],
      { value: [""], onChange: ([v]) => { want.lang = v; others.value = ""; summary(); } });
    spoken.append(others);
    others.addEventListener("change", () => { if (others.value) { spoken.set([]); want.lang = others.value; summary(); } });
    const toPick = Pick.langs(info, { value: want.to, onChange: (v) => { want.to = v; summary(); } });
    const keepPick = Pick.keep(info, { value: want.keep, onChange: (v) => { want.keep = v; summary(); } });
    const formatPick = Pick.chips([
      { value: "mkv", label: "MKV", hint: T("MKV (keeps every track)") },
      { value: "mp4", label: "MP4", hint: T("MP4 (plays everywhere)") },
      { value: "srt", label: T("Only .srt files") }], { value: [want.format], onChange: ([v]) => { want.format = v; summary(); } });
    const modelPick = Pick.chips([{ value: "", label: T("As in the settings") + (App.model() ? " (" + T(MODEL[App.model()] || App.model()) + ")" : "") },
      ...info.models.map((m) => ({ value: m.key, label: T(MODEL[m.key] || m.name), hint: T(m.name) + " (" + UI.size(m.size) + ")" }))],
    { value: [""], onChange: ([v]) => { want.model = v; summary(); } });
    const toggle = (key, label, hint) => {
      const box = h("input", { type: "checkbox", checked: want[key] || undefined });
      box.addEventListener("change", () => { want[key] = box.checked; summary(); });
      return h("label", { class: "check" }, box, h("span", {}, T(label), h("span", { class: "hint", text: T(hint) })));
    };
    // From the video: only for one video, read from the file at once.
    const sourceBox = h("div", {});
    const tracksBox = h("div", {});
    let tracks = null; // chosen 1-based audio tracks; null: the best of every language, by itself
    let fromSub = ""; // "#2" or an .srt: translate these instead of hearing the sound
    let fileInfo = null;
    const tracksBtn = h("button", { type: "button", class: "ghost", text: T("Listen closely …") });
    const toBlock = h("div", { class: "field" }, h("span", {}, T("Subtitles in"), h("span", { class: "hint", text: T("The language that is spoken always comes; the others are translated (MADLAD-400).") })), toPick);
    const several = h("p", { class: "note", hidden: true, text: T("Several videos: every video gets subtitles in the languages of its audio tracks, without translation.") });
    const summaryLine = h("p", { class: "summary" });
    const start = h("button", { type: "button", class: "primary", text: T("Start") });
    function chosenOne() {
      const p = chosen.size === 1 ? [...chosen.keys()][0] : "";
      return p && !dirs.has(p) && !p.endsWith("/") ? p : "";
    }

    // A recording (sound only) gets no video: format and kept tracks are hidden.
    const formatField = h("div", { class: "field" }, h("span", { text: T("Format") }), formatPick);
    const keepField = h("div", { class: "field" }, h("span", {}, T("Subtitles in the new video"), h("span", { class: "hint", text: T("Audio tracks always stay.") })), keepPick);
    function videoOnly(on) { formatField.hidden = keepField.hidden = !on; }

    let shown = "";
    function showCount() {
      count.textContent = chosen.size === 0 ? T("Nothing chosen yet") : T("{n} chosen", { n: chosen.size });
      paintChosen();
      start.disabled = chosen.size === 0;
      const one = chosenOne();
      const many = chosen.size > 1 || (chosen.size === 1 && !one);
      toBlock.hidden = many;
      several.hidden = !many;
      if (one !== shown && !looking) {
        shown = one;
        tracks = null;
        fromSub = "";
        fileInfo = null;
        videoOnly(true);
        tracksBox.replaceChildren();
        sourceBox.replaceChildren();
        if (one) readFile(one);
      }
      summary();
    }

    // readFile shows what the video holds: its audio tracks (the best of
    // every language on) and the subtitles that are there.
    async function readFile(path) {
      sourceBox.replaceChildren(h("p", { class: "muted", text: T("Reading the video …") }));
      let l;
      try { l = await get("/api/subtitles", { path }); } catch (err) { sourceBox.replaceChildren(errorBox(err)); return; }
      if (path !== shown) return;
      fileInfo = l;
      videoOnly(l.video);
      const audioItems = l.audio.map((t) => ({ value: t.ordinal, label: T("Track {n}", { n: t.ordinal }) + ": " + (lang ? t.labelDe : t.label) + (t.side ? " · " + T("commentary") : "") }));
      const audio = Pick.chips(audioItems, { multi: true, value: l.audio.filter((t) => t.suggested).map((t) => t.ordinal), onChange: (v) => { tracks = v; summary(); } });
      const subItems = [{ value: "", label: T("Hear the sound") }];
      for (const t of l.tracks) {
        if (!t.text) continue; // pictures cannot be translated
        subItems.push({ value: "#" + t.n, label: T("Subtitle track {n}", { n: t.n }) + ": " + (t.lang ? Pick.name(info, t.lang) : T("unknown language")) + (t.forced ? " · " + T("forced") : "") });
      }
      for (const f of l.files) subItems.push({ value: f.path, label: f.name });
      const subs = Pick.chips(subItems, { value: [""], onChange: ([v]) => { fromSub = v; audioBlock.hidden = !!v; summary(); } });
      const audioBlock = h("div", { class: "field" }, h("span", {}, T("Audio tracks"), h("span", { class: "hint", text: T("On: the best track of every language. Commentary and audio description stay off.") })), audio, h("div", { class: "row" }, tracksBtn), tracksBox);
      tracksBtn.onclick = () => listen(path, audio);
      sourceBox.replaceChildren(audioBlock); // replaceChildren would write a null as text
      if (subItems.length > 1) sourceBox.append(h("div", { class: "field" }, h("span", {}, T("Or translate subtitles that are there"), h("span", { class: "hint", text: T("Line by line with their times, without hearing the sound: quick.") })), subs));
      summary();
    }

    // summary says in one line what will happen.
    function summary() {
      const n = chosen.size;
      if (!n) { summaryLine.textContent = ""; return; }
      const one = chosenOne();
      const name = one ? chosen.get(one) : T("{n} chosen", { n });
      const to = one ? Pick.list(want.to).map((c) => Pick.name(info, c)) : [];
      let what;
      if (fromSub) what = T("the chosen subtitles translated into {langs}", { langs: to.join(", ") || "—" });
      else {
        const spokenName = want.lang ? Pick.name(info, want.lang) : T("the spoken language");
        what = T("subtitles in {lang}", { lang: spokenName }) + (want.translate ? ", " + Pick.name(info, "en") : "") + (to.length ? ", " + T("translated into {langs}", { langs: to.join(", ") }) : "") + (want.other && want.original && !want.translate ? ", " + T("Original if other languages come") : "");
      }
      const out = fileInfo && !fileInfo.video ? T("subtitles (.srt) and the text to read (.txt)") : want.format === "srt" ? T("only .srt files") : (want.format === "mp4" ? "MP4" : "MKV") + ", " +
        (want.keep === "all" ? T("old subtitle tracks stay") : want.keep === "new" ? T("only the new subtitle tracks") : T("subtitle tracks in {langs}", { langs: Pick.list(want.keep).map((c) => Pick.name(info, c)).join(", ") }));
      summaryLine.textContent = name + ": " + what + " · " + out + (want.music ? " · " + T("music") : "");
    }

    function entry(e, isDir) {
      if (e.made) {
        // A video this program wrote: shown so the folder does not look empty, never chosen.
        return h("div", { class: "entry made", title: T("Made by SuperSubtitler-v2, it is not worked on again.") },
          h("span", { class: "nobox" }), icon("check"), h("span", { class: "name", text: e.name }),
          h("span", { class: "badge", text: T("already has subtitles") }),
          h("span", { class: "size", text: UI.size(e.size || 0) }));
      }
      const box = h("input", { type: "checkbox", checked: chosen.has(e.path) || undefined, "aria-label": e.name });
      const row = h("div", { class: "entry" + (chosen.has(e.path) ? " on" : "") }, box, icon(isDir ? "folder" : (e.audio ? "music" : "film")),
        h("span", { class: "name", text: e.name }),
        e.done ? h("span", { class: "badge ok", text: T("has subtitles") }) : null,
        isDir ? null : h("span", { class: "size", text: UI.size(e.size || 0) }));
      const toggle = () => {
        if (chosen.has(e.path)) { chosen.delete(e.path); dirs.delete(e.path); } else { chosen.set(e.path, e.name); if (isDir) dirs.add(e.path); }
        box.checked = chosen.has(e.path);
        row.classList.toggle("on", box.checked);
        showCount();
      };
      box.addEventListener("click", (ev) => { ev.stopPropagation(); toggle(); box.checked = chosen.has(e.path); });
      row.addEventListener("click", () => { if (isDir) go(e.path); else toggle(); });
      return row;
    }

    async function go(path) {
      UI.showError(errBox, null);
      let l;
      try { l = await get("/api/browse", { path: path || "" }); } catch (err) { UI.showError(errBox, err); if (!current && path) return go(""); return; }
      current = l;
      if (!pre || !l.path.startsWith(pre.dir)) { // the drops folder is no place to come back to
        lastDir = l.path;
        try { localStorage.setItem("ssv2.dir", l.path); } catch (e) { /* private mode */ }
      }
      pathInput.value = l.path;
      crumbs.replaceChildren(...l.roots.map((r) => h("button", { type: "button", class: "ghost", text: r.name === "Home" ? T("Home") : r.name, onclick: () => go(r.path) })));
      const rows = [];
      if (l.parent) rows.push(h("div", { class: "entry", onclick: () => go(l.parent) }, icon("up"), h("span", { class: "name", text: T("One folder up") })));
      l.dirs.forEach((d) => rows.push(entry(d, true)));
      l.files.forEach((f) => rows.push(entry(f, false)));
      if (!l.dirs.length && !l.files.length) rows.push(h("div", { class: "none", text: T("No videos and no folders here.") }));
      listBox.replaceChildren(...rows);
      listBox.scrollTop = 0;
      showCount();
    }
    pathInput.addEventListener("keydown", (e) => { if (e.key === "Enter") go(pathInput.value.trim()); });

    // The file window of the system (Explorer, the Linux desktop's), more
    // than one file at a time; the list below stays for when there is none.
    function folderOf(p) {
      const d = p.replace(/[\\/][^\\/]*$/, "");
      return /^[A-Za-z]:$/.test(d) ? d + "\\" : (d || "/");
    }
    async function pickSys(folder) {
      UI.showError(errBox, null);
      let r;
      try {
        r = await post("/api/pick", { folder, dir: current ? current.path : "", title: T(folder ? "Choose a folder" : "Choose videos or recordings") });
      } catch (err) {
        if (err.status === 501) pickBar.hidden = true;
        UI.showError(errBox, err);
        return;
      }
      if (!r.paths.length) return;
      if (folder) {
        chosen.set(r.paths[0], r.paths[0]);
        dirs.add(r.paths[0]);
        toast(T("Every video in this folder and the folders inside it is taken."));
      } else r.paths.forEach((p) => chosen.set(p, p.split(/[\\/]/).pop()));
      // The file window starts where the last files were next time.
      await go(folder ? r.paths[0] : folderOf(r.paths[0]));
    }
    const wholeFolder = h("button", { type: "button", class: "link", text: T("Choose this whole folder") });
    wholeFolder.addEventListener("click", () => {
      if (!current) return;
      chosen.set(current.path, current.path);
      dirs.add(current.path);
      toast(T("Every video in this folder and the folders inside it is taken."));
      showCount();
    });
    const allFiles = h("button", { type: "button", class: "link", text: T("All videos here") });
    allFiles.addEventListener("click", () => {
      if (!current) return;
      current.files.filter((f) => !f.made).forEach((f) => chosen.set(f.path, f.name));
      go(current.path);
    });

    // With a file window the list of the page is folded away: one way to
    // choose, not two. It opens to show what was chosen, or on request.
    const listArea = h("div", { class: "list-area", hidden: !!info.picker },
      crumbs,
      h("div", { class: "pathbar" }, pathInput, h("button", { type: "button", class: "ghost", text: T("Open"), onclick: () => go(pathInput.value.trim()) })),
      listBox,
      h("div", { class: "choose-line" }, count, h("span", {}, allFiles, " · ", wholeFolder)));
    const showList = h("button", { type: "button", class: "link", text: T("Look through the folders here instead"), hidden: !listArea.hidden,
      onclick: () => { listArea.hidden = false; showList.hidden = true; showCount(); if (current) go(current.path); } });
    // What was chosen in the file window (or dragged in), as a plain list:
    // one by one out again, or all.
    const chosenList = h("div", { class: "files chosen-list" });
    const clearAll = h("button", { type: "button", class: "link", text: T("Clear the list"), onclick: () => { chosen.clear(); dirs.clear(); showCount(); } });
    const chosenArea = h("div", { class: "list-area", hidden: true }, chosenList, h("div", { class: "choose-line" }, h("span", { class: "muted", text: "" }), clearAll));
    function paintChosen() {
      chosenArea.hidden = !listArea.hidden || chosen.size === 0;
      chosenArea.querySelector(".choose-line .muted").textContent = count.textContent;
      pickFiles.textContent = T(chosen.size ? "Add more files …" : "Choose files …");
      chosenList.replaceChildren(...[...chosen.entries()].map(([p, name]) => {
        const dir = dirs.has(p);
        const out = h("button", { type: "button", class: "tag-x", "aria-label": T("Remove"), title: T("Remove"), text: "×",
          onclick: () => { chosen.delete(p); dirs.delete(p); showCount(); } });
        return h("div", { class: "entry" }, icon(dir ? "folder" : "film"), h("span", { class: "name", text: dir ? p : name }),
          h("span", { class: "size", text: dir ? T("every video in it") : folderOf(p) }), out);
      }));
    }
    const pickFiles = h("button", { type: "button", class: "primary", text: T("Choose files …"), onclick: () => pickSys(false) });
    const pickBar = h("div", { class: "row pickbar", hidden: !info.picker },
      pickFiles,
      h("button", { type: "button", class: "ghost", text: T("Choose a folder …"), onclick: () => pickSys(true) }),
      h("span", { class: "hint", text: T("or drag videos and recordings onto this page") }), showList);


    let looking = null; // the AbortController while tracks are listened to
    // listen hears every audio track and turns on the best of every
    // language that is really spoken (the file's tags can be wrong).
    async function listen(path, audio) {
      const what = h("span", { text: T("Listening to every audio track …") });
      const stop = h("button", { type: "button", class: "ghost", text: T("Stop") });
      tracksBox.replaceChildren(h("div", { class: "row looking" }, h("span", { class: "spinner" }), what, stop));
      tracksBtn.disabled = true;
      const ctl = new AbortController();
      looking = ctl;
      stop.addEventListener("click", () => ctl.abort());
      const started = Date.now();
      // How far it is: the program says which track it listens to.
      const poll = setInterval(async () => {
        let st;
        try { st = await get("/api/analyse/state"); } catch (err) { return; }
        if (ctl.signal.aborted || !st.running) return;
        const secs = UI.duration((Date.now() - started) / 1000);
        let text = st.tracks ? T("Listening to track {n} of {m} …", { n: st.track || 1, m: st.tracks }) : T("Getting the speech engine ready …");
        if (!st.tracks) {
          // The first time the engine or the model may still be downloading.
          const all = await get("/api/state").catch(() => null);
          const dl = all && all.download;
          if (dl && dl.what) text = T("Downloading {what}", { what: T(dl.what) }) + (dl.total > 0 ? " " + Math.round((dl.done * 100) / dl.total) + " %" : "");
        }
        if (!ctl.signal.aborted) what.textContent = text + " (" + secs + ")";
      }, 1000);
      let plan;
      try {
        plan = await post("/api/analyse", { path, model: want.model }, ctl.signal);
      } catch (err) {
        clearInterval(poll);
        looking = null;
        tracksBox.replaceChildren(ctl.signal.aborted ? h("p", { class: "muted", text: T("Stopped. The tracks are chosen by themselves when the video is worked on.") }) : errorBox(err));
        tracksBtn.disabled = false;
        return;
      }
      clearInterval(poll);
      looking = null;
      tracksBtn.disabled = false;
      tracks = plan.tracks.filter((t) => t.suggested).map((t) => t.ordinal);
      audio.set(tracks);
      const heard = plan.tracks.map((t) => T("Track {n}", { n: t.ordinal }) + ": " + (t.detected ? T("heard: {lang} ({p} %)", { lang: Pick.name(info, t.detected), p: Math.round(t.sure * 100) }) : T("unknown language")));
      tracksBox.replaceChildren(h("p", { class: "hint", text: heard.join(" · ") }));
      summary();
    }

    start.addEventListener("click", async () => {
      // A message when a video is done, also with the page in the background.
      if ("Notification" in window && Notification.permission === "default") Notification.requestPermission().catch(() => {});
      const many = !chosenOne();
      const opts = { lang: want.lang, translate: want.translate, model: want.model, force: want.force, music: want.music, other: want.other, original: want.original, format: want.format,
        tracks: tracks || [], to: many ? "" : want.to, keep: want.keep, fromSub };
      start.disabled = true;
      try {
        const r = await post("/api/jobs", { paths: [...chosen.keys()], opts });
        closeDialog();
        toast(r.added === 1 ? T("1 video in the queue") : T("{n} videos in the queue", { n: r.added }));
        App.refresh();
      } catch (err) { UI.showError(errBox, err); start.disabled = false; }
    });

    openDialog([
      h("h2", { text: T("Add videos") }),
      pre ? h("p", { class: "note", text: T("Dragged in: the results go to {dir}", { dir: pre.results }) }) : null,
      pickBar,
      chosenArea,
      listArea,
      errBox,
      h("div", { class: "options" },
        h("p", { class: "hint", text: T("Prefilled from the settings; a change here counts for these videos only.") }),
        h("h3", { text: T("From the video") }),
        h("div", { class: "field" }, h("span", { text: T("Language spoken") }), spoken),
        sourceBox,
        h("h3", { text: T("What you get") }),
        several, toBlock,
        formatField, keepField,
        h("div", { class: "field" }, h("span", { text: T("Speech model") }), modelPick),
        h("h3", { text: T("Extras") }),
        toggle("music", "Music or concert: subtitle the singing too", "The silence filter is off for this file, so sung text is heard too. Takes a bit longer."),
        toggle("other", "Translate parts in other languages", "An English song in a German film comes in German in the German subtitles."),
        toggle("original", "Also an Original track", "Everything as it is said or sung, each part in its own language: the German talk in German, the English song in English."),
        toggle("translate", "English subtitles by the speech model", "Translated by the speech model, whatever language is spoken."),
        toggle("force", "Again, even when subtitles are there", "")),
      summaryLine,
      h("div", { class: "dialog-buttons" }, h("button", { type: "button", class: "ghost", text: T("Cancel"), onclick: closeDialog }), start),
    ], { wide: true, onClose: () => { if (looking) looking.abort(); } });
    showCount();
    go(pre && !info.picker ? pre.dir : lastDir);
  }

  function langName(info, code) {
    return Pick.name(info, code);
  }

  return { open, langName };
})();
