// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only
//
// The settings page: built from the table of the program (config.go), so
// every setting of the file is here, with its explanation. Saving writes
// the same settings file the command line reads.
"use strict";

const Settings = (() => {
  const { h, get, post, errorBox, openDialog, closeDialog, toast } = UI;
  const GROUPS = [["general", "General"], ["output", "Results"], ["speech", "Speech"], ["layout", "Subtitle layout"], ["advanced", "Advanced"]];
  // Names of the values of a choice, for people.
  const CHOICES = {
    auto: "Like the system", en: "English", de: "Deutsch",
    fast: "fast (small, 260 MB)", balanced: "balanced (large-v3-turbo, 870 MB)", best: "best (large-v3, 1.1 GB, translates)",
    mkv: "MKV (keeps every track)", mp4: "MP4 (plays everywhere)",
    all: "Keep all", new: "Only the new ones",
  };

  // Settings that are clicked instead of typed (pick.js).
  const PICK = {
    translateTo: (info, v, set) => Pick.langs(info, { value: v, onChange: set }),
    keepSubtitles: (info, v, set) => Pick.keep(info, { value: v, onChange: set }),
  };

  async function open(info) {
    let data;
    try { data = await get("/api/settings"); } catch (err) { toast(T(err.msg), true); return; }
    const values = {};
    const controls = {};
    const pages = {};
    const tabs = h("div", { class: "tabs", role: "tablist" });
    const body = h("div", { class: "settings-body" });
    const errBox = errorBox(null);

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

    for (const s of data.settings) {
      values[s.key] = s.value;
      let control;
      const def = h("span", { class: "default", text: " · " + T("standard: {v}", { v: s.default === "" ? T("empty") : (CHOICES[s.default] ? T(CHOICES[s.default]) : s.default) }) });
      if (s.bool) {
        control = h("input", { type: "checkbox", checked: s.value === "true" || undefined });
        control.addEventListener("change", () => { values[s.key] = control.checked ? "true" : "false"; });
        pages[s.group].append(h("div", { class: "setting" },
          h("label", { class: "check" }, control, h("span", {}, T(s.label), h("span", { class: "hint", text: T(s.comment) })))));
      } else {
        if (PICK[s.key] && info) {
          control = PICK[s.key](info, s.value, (v) => { values[s.key] = v; });
          pages[s.group].append(h("div", { class: "setting" },
            h("div", { class: "field" }, h("span", {}, T(s.label), def), control, h("span", { class: "hint", text: T(s.comment) }))));
          controls[s.key] = control;
          continue;
        }
        if (s.choices && s.choices.length <= 4) {
          control = Pick.chips(s.choices.map((c) => ({ value: c, label: CHOICES[c] ? T(CHOICES[c]) : c })), { value: [s.value], onChange: ([v]) => { values[s.key] = v; } });
          pages[s.group].append(h("div", { class: "setting" },
            h("div", { class: "field" }, h("span", {}, T(s.label), def), control, h("span", { class: "hint", text: T(s.comment) }))));
          controls[s.key] = control;
          continue;
        }
        if (s.choices) {
          control = h("select", {}, s.choices.map((c) => h("option", { value: c, selected: c === s.value || undefined, text: CHOICES[c] ? T(CHOICES[c]) : c })));
          if (!s.choices.includes(s.value)) control.append(h("option", { value: s.value, selected: true, text: s.value }));
        } else {
          control = h("input", { type: "text", value: s.value, spellcheck: "false" });
        }
        control.addEventListener("change", () => { values[s.key] = control.value; });
        control.addEventListener("input", () => { values[s.key] = control.value; });
        pages[s.group].append(h("div", { class: "setting" },
          h("label", { class: "field" }, h("span", {}, T(s.label), def), control, h("span", { class: "hint", text: T(s.comment) }))));
      }
      controls[s.key] = control;
    }
    show("general");

    const save = h("button", { type: "button", class: "primary", text: T("Save") });
    save.addEventListener("click", async () => {
      const changed = {};
      for (const s of data.settings) if (values[s.key] !== s.value) changed[s.key] = values[s.key];
      if (!Object.keys(changed).length) { closeDialog(); return; }
      save.disabled = true;
      try {
        const r = await post("/api/settings", { values: changed });
        closeDialog();
        toast(r.restart ? T("Saved. The new port counts from the next start.") : T("Saved."));
        if ("uiLanguage" in changed && changed.uiLanguage !== "auto") I18N.set(changed.uiLanguage);
        App.refresh();
      } catch (err) {
        save.disabled = false;
        UI.showError(errBox, err);
        const key = Object.keys(changed).find((k) => (err.msg || "").includes(k));
        if (key) { const s = data.settings.find((x) => x.key === key); show(s.group); controls[key].focus(); }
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
