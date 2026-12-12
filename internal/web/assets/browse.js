// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only
//
// "Add videos": a folder browser of this computer (nothing is uploaded,
// the program reads the videos where they are), then the choices for
// these videos: language, translation, model, audio tracks.
"use strict";

const Browse = (() => {
  const { h, icon, get, post, errorBox, openDialog, closeDialog, toast } = UI;
  let lastDir = "";
  try { lastDir = localStorage.getItem("ssv2.dir") || ""; } catch (e) { /* private mode */ }

  function open(info) {
    const chosen = new Map(); // path -> name
    const listBox = h("div", { class: "files" });
    const pathInput = h("input", { type: "text", "aria-label": T("Folder"), spellcheck: "false" });
    const crumbs = h("div", { class: "crumbs" });
    const count = h("span", { class: "muted" });
    const errBox = errorBox(null);
    let current = null;

    const langSel = h("select", {}, h("option", { value: "", text: T("Find out by itself") }),
      info.languages.map((l) => h("option", { value: l.code, text: I18N.lang() === "de" ? l.de : l.en })));
    const translate = h("input", { type: "checkbox" });
    const modelSel = h("select", {}, h("option", { value: "", text: T("As in the settings") + (App.model() ? " (" + App.model() + ")" : "") }),
      info.models.map((m) => h("option", { value: m.key, text: T(m.name) + " (" + UI.size(m.size) + ")" })));
    const force = h("input", { type: "checkbox" });
    const music = h("input", { type: "checkbox" });
    const toInput = h("input", { type: "text", value: App.translateTo(), placeholder: T("e.g. de or de,fr"), spellcheck: "false" });
    const keepInput = h("input", { type: "text", value: App.keepSubtitles(), placeholder: T("all, new or de,en"), spellcheck: "false" });
    const tracksBox = h("div", {});
    let tracks = null; // chosen 1-based tracks after "Choose audio tracks"
    const tracksBtn = h("button", { type: "button", class: "ghost", text: T("Choose audio tracks …") });
    // Translate subtitles that are there already instead of hearing the sound.
    const subsBtn = h("button", { type: "button", class: "ghost", text: T("Translate existing subtitles …") });
    const subsBox = h("div", {});
    let fromSub = "";
    const start = h("button", { type: "button", class: "primary", text: T("Start") });

    function showCount() {
      count.textContent = chosen.size === 0 ? T("Nothing chosen yet") : T("{n} chosen", { n: chosen.size });
      start.disabled = chosen.size === 0;
      const one = chosen.size === 1 && ![...chosen.keys()][0].endsWith("/") && current && current.files.some((f) => chosen.has(f.path));
      if (looking) return;
      tracksBtn.disabled = !one;
      subsBtn.disabled = !one;
      if (!one) { tracks = null; tracksBox.replaceChildren(); fromSub = ""; subsBox.replaceChildren(); }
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
      const row = h("div", { class: "entry" + (chosen.has(e.path) ? " on" : "") }, box, icon(isDir ? "folder" : (/\.(mp3|m4a|wav|flac|aac|ogg|opus|m4b|wma|mka)$/i.test(e.name) ? "music" : "film")),
        h("span", { class: "name", text: e.name }),
        e.done ? h("span", { class: "badge ok", text: T("has subtitles") }) : null,
        isDir ? null : h("span", { class: "size", text: UI.size(e.size || 0) }));
      const toggle = () => {
        if (chosen.has(e.path)) chosen.delete(e.path); else chosen.set(e.path, e.name);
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
      lastDir = l.path;
      try { localStorage.setItem("ssv2.dir", l.path); } catch (e) { /* private mode */ }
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

    const wholeFolder = h("button", { type: "button", class: "link", text: T("Choose this whole folder") });
    wholeFolder.addEventListener("click", () => {
      if (!current) return;
      chosen.set(current.path, current.path);
      toast(T("Every video in this folder and the folders inside it is taken."));
      showCount();
    });
    const allFiles = h("button", { type: "button", class: "link", text: T("All videos here") });
    allFiles.addEventListener("click", () => {
      if (!current) return;
      current.files.filter((f) => !f.made).forEach((f) => chosen.set(f.path, f.name));
      go(current.path);
    });

    subsBtn.addEventListener("click", async () => {
      const path = [...chosen.keys()][0];
      subsBtn.disabled = true;
      let l;
      try {
        l = await get("/api/subtitles?path=" + encodeURIComponent(path));
      } catch (err) {
        subsBox.replaceChildren(errorBox(err));
        subsBtn.disabled = false;
        return;
      }
      subsBtn.disabled = false;
      const list = h("ul", { class: "tracks" });
      const choice = (value, label, hint, usable) => {
        const r = h("input", { type: "radio", name: "fromsub", value, checked: value === fromSub || undefined, disabled: !usable || undefined });
        r.addEventListener("change", () => { fromSub = value; });
        list.append(h("li", {}, h("label", { class: "check" }, r, h("span", {}, label, hint ? h("span", { class: "hint", text: hint }) : null))));
      };
      choice("", T("No: hear the sound and write down what is said"), "", true);
      for (const t of l.tracks) {
        const name = (t.lang ? langName(info, t.lang) : T("unknown language")) + (t.title ? " · " + t.title : "") + (t.forced ? " · " + T("forced") : "");
        choice("#" + t.n, h("span", {}, h("strong", { text: T("Subtitle track {n}", { n: t.n }) + ": " }), name),
          t.text ? "" : T("Pictures ({codec}), cannot be translated", { codec: t.codec }), t.text);
      }
      for (const f of l.files) {
        choice(f.path, h("span", {}, h("strong", { text: T("File") + ": " }), f.name), f.lang ? langName(info, f.lang) : "", true);
      }
      const none = l.tracks.length === 0 && l.files.length === 0;
      subsBox.replaceChildren(
        h("p", { class: "hint", text: none ? T("This video has no subtitles, and there is no .srt file next to it.") : T("The chosen subtitles are translated into the languages of 'Also subtitles in', with their times as they are. No sound is heard, so it is quick.") }),
        list);
    });

    let looking = null; // the AbortController while tracks are listened to
    tracksBtn.addEventListener("click", async () => {
      const path = [...chosen.keys()][0];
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
        plan = await post("/api/analyse", { path, model: modelSel.value }, ctl.signal);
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
      const list = h("ul", { class: "tracks" });
      for (const t of plan.tracks) {
        const box = h("input", { type: "checkbox", checked: t.suggested || undefined });
        box.addEventListener("change", () => {
          tracks = tracks.filter((n) => n !== t.ordinal);
          if (box.checked) tracks.push(t.ordinal);
          tracks.sort((a, b) => a - b);
        });
        const heard = t.detected ? T("heard: {lang} ({p} %)", { lang: langName(info, t.detected), p: Math.round(t.sure * 100) }) : "";
        list.append(h("li", {}, h("label", { class: "check" }, box,
          h("span", {}, h("strong", { text: T("Track {n}", { n: t.ordinal }) + ": " }), I18N.lang() === "de" ? t.labelDe : t.label,
            heard ? h("span", { class: "hint", text: heard }) : null,
            t.side ? h("span", { class: "hint", text: T("Commentary or audio description: not taken by itself.") }) : null))));
      }
      tracksBox.replaceChildren(h("p", { class: "hint", text: T("Ticked: the best track of every language. Untick or tick as you like.") }), list);
    });

    start.addEventListener("click", async () => {
      const opts = { lang: langSel.value, translate: translate.checked, model: modelSel.value, force: force.checked, music: music.checked, tracks: tracks || [], to: toInput.value.trim(), keep: keepInput.value.trim() || "all", fromSub };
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
      crumbs,
      h("div", { class: "pathbar" }, pathInput, h("button", { type: "button", class: "ghost", text: T("Open"), onclick: () => go(pathInput.value.trim()) })),
      listBox,
      h("div", { class: "choose-line" }, count, h("span", {}, allFiles, " · ", wholeFolder)),
      errBox,
      h("div", { class: "options" },
        h("p", { class: "hint", text: T("Prefilled from the settings; a change here counts for these videos only.") }),
        h("div", { class: "grid2" },
          h("label", { class: "field" }, h("span", { text: T("Language spoken") }), langSel),
          h("label", { class: "field" }, h("span", { text: T("Speech model") }), modelSel)),
        h("label", { class: "check" }, translate, h("span", {}, T("Subtitles in English"), h("span", { class: "hint", text: T("Translated by the speech model, whatever language is spoken.") }))),
        h("label", { class: "field" }, h("span", {}, T("Also subtitles in"), h("span", { class: "hint", text: T("Translated from what is spoken (MADLAD-400). Empty: only the spoken language.") })), toInput),
        h("label", { class: "field" }, h("span", {}, T("Subtitles in the new video"), h("span", { class: "hint", text: T("all: the old and the new ones; new: only the new ones; or languages like de,en. Audio tracks always stay.") })), keepInput),
        h("label", { class: "check" }, music, h("span", {}, T("Music or concert: subtitle the singing too"), h("span", { class: "hint", text: T("The silence filter is off for this file, so sung text is heard too. Takes a bit longer.") }))),
        h("label", { class: "check" }, force, h("span", {}, T("Again, even when subtitles are there"))),
        h("div", { class: "row" }, tracksBtn, subsBtn), tracksBox, subsBox),
      h("div", { class: "dialog-buttons" }, h("button", { type: "button", class: "ghost", text: T("Cancel"), onclick: closeDialog }), start),
    ], { wide: true, onClose: () => { if (looking) looking.abort(); } });
    showCount();
    go(lastDir);
  }

  function langName(info, code) {
    const l = info.languages.find((x) => x.code === code);
    return l ? (I18N.lang() === "de" ? l.de : l.en) : code;
  }

  return { open, langName };
})();
