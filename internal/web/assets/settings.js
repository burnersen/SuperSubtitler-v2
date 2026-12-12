// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only
//
// The settings page: built from the table of the program (config.go), so
// every setting of the file is here. Saving writes the same settings file
// the command line reads. Most settings are clicked or slid, not typed:
// switches, buttons, sliders with words at their ends, folders chosen in
// the file window, and a live example of a subtitle for its layout.
"use strict";

const Settings = (() => {
  const { h, get, post, errorBox, openDialog, closeDialog, toast } = UI;
  const GROUPS = [["general", "General"], ["output", "Results"], ["speech", "Speech"], ["layout", "Subtitle layout"], ["words", "Filter words"], ["advanced", "Advanced"]];
  // Names of the values of a choice, for people.
  const CHOICES = {
    auto: "Like the system", en: "English", de: "Deutsch",
    fast: "fast (small, 260 MB)", balanced: "balanced (large-v3-turbo, 870 MB)", best: "best (large-v3, 1.1 GB, translates)",
    mkv: "MKV (keeps every track)", mp4: "MP4 (plays everywhere)",
    all: "Keep all", new: "Only the new ones",
  };
  // Labels on the page where the one of the settings file has a unit in it.
  const LABEL = {
    silencePadMs: "Sound around speech", minDurationMs: "Shortest showing time", maxDurationMs: "Longest showing time",
    minGapMs: "Pause between subtitles", newSubtitleAfterMs: "New subtitle after a pause of", maxCharsPerSecond: "Reading speed",
    beamSize: "Care per word", silenceThreshold: "Speech detection",
  };
  // Short explanations for the page (the settings file keeps the long ones).
  const HINT = {
    model: "Bigger understands more and is slower. Best also translates into English.",
    gpu: "Any graphics card with a Vulkan driver (NVIDIA, AMD, Intel). Off: the processor only.",
    threads: "How many processor cores the speech engine uses.",
    container: "MKV keeps every track. MP4 plays on more TVs and phones (becomes MKV when a track does not fit).",
    srtOnly: "Only the .srt files, no video with the subtitles inside.",
    keepSubtitles: "Which subtitle tracks the new video gets. Audio tracks always stay.",
    translateTo: "Translated from what is spoken (MADLAD-400, 1.8 GB, downloaded once). A language spoken in the file is not translated.",
    outputFolder: "Empty: next to the video.",
    watchFolder: "Every video that lands there gets subtitles by itself while the program runs. Empty: off.",
    silenceFilter: "Subtitles only while someone speaks, nothing made up in music or silence.",
    silencePadMs: "Sound kept before and after speech.",
    otherLanguages: "An English song in a German film is written down and translated into German.",
    originalTrack: "One more track with everything as it is said or sung, each part in its own language. Only when another language is heard.",
    beamSize: "More care is a little better and slower.",
    prompt: "Names, places and terms, so they are written right. Type one and press Enter.",
    maxCharsPerSecond: "A subtitle stays longer when it would be read faster.",
    minGapMs: "A short gap between two subtitles against flicker.",
    newSubtitleAfterMs: "A pause in speech this long starts a new subtitle.",
    port: "Only on this computer (127.0.0.1), never on the network. Counts from the next start.",
    openBrowser: "Opens the page when the program starts.",
    checkFiles: "Use downloaded files only when size and SHA-256 match the tested list. Off: any file of the right name.",
    newestFiles: "The newest FFmpeg and speech models from their original source instead of the tested ones (not checked).",
    enginePath: "Empty: the built-in one.",
    ffmpegPath: "Empty: the built-in one. system: the one installed on this computer.",
  };
  const EXPERT = ["checkFiles", "newestFiles", "enginePath", "ffmpegPath"];
  const LAYOUT = ["maxCharsPerLine", "maxLines", "maxCharsPerSecond", "minDurationMs", "maxDurationMs", "minGapMs", "newSubtitleAfterMs"];
  const PRESETS = [
    ["Standard (like Netflix)", { maxCharsPerLine: "42", maxLines: "2", maxCharsPerSecond: "17", minDurationMs: "833", maxDurationMs: "7000", minGapMs: "83", newSubtitleAfterMs: "500" }],
    ["Big and calm", { maxCharsPerLine: "36", maxLines: "2", maxCharsPerSecond: "13", minDurationMs: "1200", maxDurationMs: "8000", minGapMs: "120", newSubtitleAfterMs: "700" }],
    ["Short and snappy", { maxCharsPerLine: "32", maxLines: "1", maxCharsPerSecond: "20", minDurationMs: "600", maxDurationMs: "4000", minGapMs: "83", newSubtitleAfterMs: "400" }],
  ];

  const num = (v, digits = 0) => Number(v).toLocaleString(I18N.lang(), { maximumFractionDigits: digits });
  const secs = (ms) => num(ms / 1000, 2) + " s";

  // slider: a range with its value in words and words at both ends.
  function slider(value, { min, max, step, show, left, right }, onChange) {
    const input = h("input", { type: "range", min, max, step, value });
    const out = h("span", { class: "slider-value", text: show(value) });
    input.addEventListener("input", () => { out.textContent = show(input.value); onChange(input.value); });
    return h("div", { class: "slider" }, h("div", { class: "slider-row" }, input, out),
      left || right ? h("div", { class: "slider-ends" }, h("span", { text: left ? T(left) : "" }), h("span", { text: right ? T(right) : "" })) : null);
  }

  // tags: words as cards; typed one at a time, removed with their x.
  function tags(value, onChange) {
    return tagBox(value.split(",").map((w) => w.trim()).filter(Boolean), (words) => onChange(words.join(", ")), true);
  }

  // tagBox edits a list of words as tags; comma also ends a word if split.
  function tagBox(start, onChange, split) {
    const words = [...start];
    const box = h("div", { class: "chips tags" });
    const input = h("input", { type: "text", class: "tag-input", placeholder: T("Add a word …"), spellcheck: "false" });
    function paint() {
      box.replaceChildren(...words.map((w, i) => h("span", { class: "chip on" }, w,
        h("button", { type: "button", class: "tag-x", "aria-label": T("Remove"), text: "×", onclick: () => { words.splice(i, 1); paint(); changed(); } }))), input);
    }
    const changed = () => onChange([...words]);
    const has = (w) => words.some((x) => x.toLowerCase() === w.toLowerCase());
    const take = () => {
      const parts = split ? input.value.split(",") : [input.value];
      for (const w of parts.map((x) => x.trim()).filter(Boolean)) if (!has(w)) words.push(w);
      input.value = "";
      paint();
      changed();
      input.focus();
    };
    input.addEventListener("keydown", (e) => {
      if (e.key === "Enter" || (split && e.key === ",")) { e.preventDefault(); take(); }
      if (e.key === "Backspace" && !input.value && words.length) { words.pop(); paint(); changed(); input.focus(); }
    });
    input.addEventListener("blur", () => { if (input.value.trim()) take(); });
    box.set = (list) => { words.splice(0, words.length, ...list); paint(); };
    box.add = (list) => { const n = words.length; for (const w of list) if (!has(w)) words.push(w); paint(); changed(); return words.length - n; };
    paint();
    return box;
  }

  // wordsPage: the words that take a subtitle out (cleaner.txt).
  function wordsPage(data, onChange) {
    const now = { anywhere: [...data.words.anywhere], whole: [...data.words.whole] };
    const set = (k) => (list) => { now[k] = list; onChange(now); };
    const anywhere = tagBox(now.anywhere, set("anywhere"), false);
    const whole = tagBox(now.whole, set("whole"), false);
    const file = h("input", { type: "file", accept: ".txt,text/plain", hidden: true });
    file.addEventListener("change", async () => {
      const f = file.files[0];
      file.value = "";
      if (!f) return;
      try {
        const got = await post("/api/words/read", { text: await f.text() });
        const n = anywhere.add(got.anywhere) + whole.add(got.whole);
        toast(T("{n} new words taken over.", { n }));
      } catch (err) { toast(T(err.msg), true); }
    });
    const take = h("button", { type: "button", class: "ghost", text: T("Take over an old list …"), onclick: () => file.click() });
    const reset = h("button", { type: "button", class: "link", text: T("Back to standard"), onclick: () => {
      anywhere.set(data.standard.anywhere); whole.set(data.standard.whole);
      now.anywhere = [...data.standard.anywhere]; now.whole = [...data.standard.whole];
      onChange(now);
    } });
    return [
      h("p", { class: "hint", text: T("A subtitle with one of these words is left out. The speech model sometimes writes such lines into silence or music, like credits of other subtitles or a channel's name.") }),
      h("div", { class: "setting" }, h("div", { class: "field" }, h("span", { class: "field-label", text: T("Anywhere in the subtitle") }), anywhere,
        h("span", { class: "hint", text: T("“ZDF” also takes out “Ein Film vom ZDF”.") }))),
      h("div", { class: "setting" }, h("div", { class: "field" }, h("span", { class: "field-label", text: T("Only as the whole subtitle") }), whole,
        h("span", { class: "hint", text: T("“2017” takes out a subtitle that says only “2017”, but keeps “Im Jahr 2017”.") }))),
      h("div", { class: "setting words-buttons" }, take, reset, file,
        h("span", { class: "hint", text: T("An old list (SuperSubtitler_SRTCleaner.txt next to the old program) is added to these words.") })),
    ];
  }

  // place: a folder or file, typed or chosen in the file window.
  function place(info, value, folder, onChange) {
    const input = h("input", { type: "text", value, spellcheck: "false", placeholder: T(folder ? "No folder" : "Built-in") });
    input.addEventListener("input", () => onChange(input.value.trim()));
    const choose = h("button", { type: "button", class: "ghost", text: T(folder ? "Choose …" : "Choose file …"), hidden: !info.picker });
    choose.addEventListener("click", async () => {
      try {
        const r = await post("/api/pick", { folder, dir: input.value.trim(), title: T(folder ? "Choose a folder" : "Choose a file") });
        if (r.paths.length) { input.value = r.paths[0]; onChange(r.paths[0]); }
      } catch (err) { toast(T(err.msg), true); }
    });
    const clear = h("button", { type: "button", class: "ghost", text: T("Empty"), onclick: () => { input.value = ""; onChange(""); } });
    return h("div", { class: "pathbar" }, input, choose, clear);
  }

  // control builds what a setting is changed with, at value.
  function control(info, s, value, onChange) {
    const set = (v) => onChange(String(v));
    switch (s.key) {
      case "translateTo": return Pick.langs(info, { value, onChange: set });
      case "keepSubtitles": return Pick.keep(info, { value, onChange: set });
      case "prompt": return tags(value, set);
      case "outputFolder": case "watchFolder": return place(info, value, true, set);
      case "enginePath": case "ffmpegPath": return place(info, value, false, set);
      case "port": {
        const input = h("input", { type: "number", min: 1024, max: 65535, value, class: "short" });
        input.addEventListener("input", () => set(input.value));
        return input;
      }
      case "threads": {
        const most = Math.max(2, navigator.hardwareConcurrency || 8);
        return slider(value, { min: 0, max: Math.max(most, Number(value)), step: 1, show: (v) => (Number(v) === 0 ? T("All") : T("{n} cores", { n: v })), left: "All", right: T("{n} cores", { n: most }) }, set);
      }
      case "silenceThreshold":
        return slider(value, { min: 0.1, max: 0.9, step: 0.05, show: (v) => (v <= 0.3 ? T("sensitive") : v >= 0.7 ? T("strict") : T("balanced")) + " · " + num(v, 2), left: "Finds quiet speech too", right: "Ignores more noise" }, set);
      case "silencePadMs": return slider(value, { min: 0, max: 2000, step: 50, show: secs, left: "Close to the words", right: "More sound around" }, set);
      case "beamSize": {
        const items = [["1", "Quick"], ["3", "Normal"], ["5", "Careful"], ["8", "Very careful"]].map(([v, l]) => ({ value: v, label: T(l) }));
        if (!items.some((i) => i.value === value)) items.push({ value, label: value });
        return Pick.chips(items, { value: [value], onChange: ([v]) => set(v) });
      }
      case "maxLines": return Pick.chips(["1", "2", "3"].map((v) => ({ value: v, label: v })), { value: [value], onChange: ([v]) => set(v) });
      case "maxCharsPerLine": return slider(value, { min: 20, max: 80, step: 1, show: (v) => T("{n} characters", { n: v }), left: "Narrow", right: "Wide" }, set);
      case "maxCharsPerSecond": return slider(value, { min: 5, max: 40, step: 1, show: (v) => T("{n} characters a second", { n: num(v, 1) }), left: "For slow readers", right: "For fast readers" }, set);
      case "minDurationMs": return slider(value, { min: 200, max: 5000, step: 50, show: secs }, set);
      case "maxDurationMs": return slider(value, { min: 1000, max: 20000, step: 250, show: secs }, set);
      case "minGapMs": return slider(value, { min: 0, max: 1000, step: 10, show: secs }, set);
      case "newSubtitleAfterMs": return slider(value, { min: 100, max: 5000, step: 50, show: secs }, set);
    }
    if (s.bool) {
      const input = h("input", { type: "checkbox", class: "switch", role: "switch", checked: value === "true" || undefined });
      input.addEventListener("change", () => set(input.checked ? "true" : "false"));
      return input;
    }
    if (s.choices) {
      const items = s.choices.map((c) => ({ value: c, label: CHOICES[c] ? T(CHOICES[c]) : c }));
      if (!s.choices.includes(value)) items.push({ value, label: s.key === "model" ? T("Own model file") : value });
      return Pick.chips(items, { value: [value], onChange: ([v]) => set(v) });
    }
    const input = h("input", { type: "text", value, spellcheck: "false" });
    input.addEventListener("input", () => set(input.value));
    return input;
  }

  // preview shows a made-up subtitle as the layout settings would show it.
  const SAMPLE = {
    en: "I asked you to say it again, and I will keep on asking until you finally tell me the whole truth about that night.",
    de: "Ich habe dich gebeten, es noch einmal zu sagen, und ich frage weiter, bis du mir endlich die ganze Wahrheit über diese Nacht erzählst.",
  };
  function cut(text, width, lines) {
    const out = [[]];
    let len = 0;
    for (const w of text.split(" ")) {
      if (len && len + 1 + w.length > width) {
        if (out.length === lines) return { shown: out.map((l) => l.join(" ")), rest: true };
        out.push([]);
        len = 0;
      }
      out[out.length - 1].push(w);
      len += (len ? 1 : 0) + w.length;
    }
    return { shown: out.map((l) => l.join(" ")), rest: false };
  }
  function preview(values) {
    const box = h("div", { class: "sub-preview" });
    function paint() {
      if (LAYOUT.some((k) => values[k] === undefined)) return;
      const v = Object.fromEntries(LAYOUT.map((k) => [k, Number(values[k])]));
      const { shown, rest } = cut(SAMPLE[I18N.lang() === "de" ? "de" : "en"], v.maxCharsPerLine, v.maxLines);
      const chars = shown.join(" ").length;
      const ms = Math.min(v.maxDurationMs, Math.max(v.minDurationMs, (chars / v.maxCharsPerSecond) * 1000));
      box.replaceChildren(
        h("div", { class: "sub-screen" }, h("div", { class: "sub-lines" }, shown.map((l) => h("span", { text: l })))),
        h("p", { class: "hint", text: T("Stays at least {s} on the screen", { s: secs(Math.round(ms)) }) + (rest ? " · " + T("the rest comes in the next subtitle") : "") }));
    }
    paint();
    box.paint = paint;
    return box;
  }

  async function open(info) {
    let data, words;
    try { [data, words] = await Promise.all([get("/api/settings"), get("/api/words")]); } catch (err) { toast(T(err.msg), true); return; }
    let newWords = null;
    const values = {};
    const pages = {};
    const fields = {}; // key -> rebuild(value)
    const tabs = h("div", { class: "tabs", role: "tablist" });
    const body = h("div", { class: "settings-body" });
    const errBox = errorBox(null);
    const byKey = Object.fromEntries(data.settings.map((s) => [s.key, s]));

    for (const [g, name] of GROUPS) {
      pages[g] = h("div", { hidden: true });
      const b = h("button", { type: "button", text: T(name) });
      b.addEventListener("click", () => show(g));
      b.dataset.group = g;
      tabs.append(b);
      body.append(pages[g]);
    }
    function show(g) {
      for (const k of Object.keys(pages)) pages[k].hidden = k !== g;
      tabs.querySelectorAll("button").forEach((b) => b.classList.toggle("on", b.dataset.group === g));
    }

    // The layout page starts with ready layouts and the example.
    const look = preview(values);
    const presets = Pick.chips(PRESETS.map(([name]) => ({ value: name, label: T(name) })), {
      value: [], onChange: ([name]) => {
        const p = PRESETS.find(([n]) => n === name);
        if (p) for (const [k, v] of Object.entries(p[1])) fields[k](v);
        look.paint();
      },
    });
    const markPreset = () => {
      const p = PRESETS.find(([, vals]) => Object.entries(vals).every(([k, v]) => Number(values[k]) === Number(v)));
      presets.set(p ? [p[0]] : []);
    };
    pages.layout.append(h("div", { class: "setting" }, h("div", { class: "field" }, h("span", { text: T("Ready layouts") }), presets)), look);
    const expert = h("details", { class: "expert" }, h("summary", { text: T("For experts") }));

    for (const s of data.settings) {
      values[s.key] = s.value;
      const reset = h("button", { type: "button", class: "link reset", text: T("Back to standard") });
      const label = h("span", { class: "field-head" }, h("span", { class: "field-label", text: T(LABEL[s.key] || s.label) }), reset);
      const hint = HINT[s.key] ? h("span", { class: "hint", text: T(HINT[s.key]) }) : null;
      let ctl;
      const changed = (v) => {
        values[s.key] = v;
        reset.hidden = v === s.default;
        if (LAYOUT.includes(s.key)) { look.paint(); markPreset(); }
      };
      fields[s.key] = (v) => {
        const fresh = control(info, s, v, changed);
        ctl.replaceWith(fresh);
        ctl = fresh;
        changed(v);
      };
      ctl = control(info, s, s.value, changed);
      reset.hidden = s.value === s.default;
      reset.addEventListener("click", () => fields[s.key](s.default));
      const row = s.bool
        ? h("div", { class: "setting switch-row" }, h("label", { class: "switch-label" }, h("span", {}, label, hint), ctl))
        : h("div", { class: "setting" }, h("div", { class: "field" }, label, ctl, hint));
      (EXPERT.includes(s.key) ? expert : pages[s.group]).append(row);
    }
    pages.advanced.append(expert);
    pages.words.append(...wordsPage(words, (w) => { newWords = w; }));
    markPreset();
    look.paint(); // now that every value is known
    show("general");

    const save = h("button", { type: "button", class: "primary", text: T("Save") });
    save.addEventListener("click", async () => {
      const changed = {};
      for (const s of data.settings) if (values[s.key] !== s.value) changed[s.key] = values[s.key];
      if (!Object.keys(changed).length && !newWords) { closeDialog(); return; }
      save.disabled = true;
      try {
        if (newWords) await post("/api/words", newWords);
        newWords = null;
        const r = Object.keys(changed).length ? await post("/api/settings", { values: changed }) : {};
        closeDialog();
        toast(r.restart ? T("Saved. The new port counts from the next start.") : T("Saved."));
        if ("uiLanguage" in changed && changed.uiLanguage !== "auto") I18N.set(changed.uiLanguage);
        App.refresh();
      } catch (err) {
        save.disabled = false;
        UI.showError(errBox, err);
        const key = Object.keys(changed).find((k) => (err.msg || "").includes(k));
        if (key && byKey[key]) {
          show(byKey[key].group);
          if (EXPERT.includes(key)) expert.open = true;
        }
      }
    });

    openDialog([
      h("h2", { text: T("Settings") }), tabs, body, errBox,
      h("p", { class: "hint", text: T("Kept in {file}; the command line uses the same settings.", { file: data.file }) }),
      h("div", { class: "dialog-buttons" }, h("button", { type: "button", class: "ghost", text: T("Cancel"), onclick: closeDialog }), save),
    ], { wide: true });
  }

  return { open };
})();
