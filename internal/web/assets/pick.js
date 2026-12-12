// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only
//
// Choices to click instead of codes to type: buttons that are on or off,
// one or several at a time, and the languages with German and English in
// front. Used by "Add videos" and the settings; what they give back is
// what the settings file holds ("de,ru", "all", "mkv").
"use strict";

const Pick = (() => {
  const { h } = UI;
  // The most used languages after German and English, in this order.
  const COMMON = ["fr", "es", "it", "nl", "pl", "ru", "uk", "cs", "tr", "pt", "sv", "ar", "ja", "zh"];

  // chips: items [{value, label, hint}]; one or several on (multi). onChange
  // gets the values that are on, in the order of the items.
  function chips(items, { multi = false, value = [], onChange = () => {} } = {}) {
    const on = new Set(value);
    const box = h("div", { class: "chips", role: multi ? "group" : "radiogroup" });
    const buttons = [];
    function paint() {
      for (const [b, it] of buttons) {
        b.classList.toggle("on", on.has(it.value));
        b.setAttribute(multi ? "aria-pressed" : "aria-checked", on.has(it.value) ? "true" : "false");
      }
    }
    function add(it) {
      const b = h("button", { type: "button", class: "chip", role: multi ? null : "radio", title: it.hint || null }, it.label);
      b.addEventListener("click", () => {
        if (multi) {
          if (on.has(it.value)) on.delete(it.value); else on.add(it.value);
        } else {
          on.clear();
          on.add(it.value);
        }
        paint();
        onChange(items.filter((x) => on.has(x.value)).map((x) => x.value));
      });
      buttons.push([b, it]);
      box.append(b);
    }
    items.forEach(add);
    paint();
    box.values = () => items.filter((x) => on.has(x.value)).map((x) => x.value);
    // set turns these on (and every other off).
    box.set = (vals) => { on.clear(); vals.forEach((v) => on.add(v)); paint(); };
    // more adds an item at the end, on.
    box.more = (it) => { if (items.some((x) => x.value === it.value)) { on.add(it.value); } else { items.push(it); add(it); on.add(it.value); } paint(); };
    return box;
  }

  function name(info, code) {
    const l = info.languages.find((x) => x.code === code);
    return l ? (I18N.lang() === "de" ? l.de : l.en) : code;
  }

  function list(v) {
    return (v || "").split(",").map((x) => x.trim().toLowerCase()).filter((x) => x && x !== "none");
  }

  // langs: several languages to click, German and English first, then the
  // most used ones, then "More …" with every language by its name.
  // value and onChange: "de,ru" as the settings file holds it.
  function langs(info, { value = "", onChange = () => {}, extra = [] } = {}) {
    const chosen = list(value);
    const codes = ["de", "en", ...COMMON];
    for (const c of [...extra, ...chosen]) if (!codes.includes(c)) codes.push(c);
    const items = codes.map((c) => ({ value: c, label: name(info, c) }));
    const box = chips(items, { multi: true, value: chosen, onChange: (v) => onChange(v.join(",")) });
    const more = h("select", { class: "chip-more", "aria-label": T("More languages") },
      h("option", { value: "", text: T("More …") }),
      [...info.languages].sort((a, b) => name(info, a.code).localeCompare(name(info, b.code)))
        .filter((l) => !codes.includes(l.code)).map((l) => h("option", { value: l.code, text: name(info, l.code) })));
    more.addEventListener("change", () => {
      if (!more.value) return;
      box.more({ value: more.value, label: name(info, more.value) });
      more.querySelector(`option[value="${more.value}"]`).remove();
      more.value = "";
      onChange(box.values().join(","));
    });
    box.append(more);
    return box;
  }

  // keep: which subtitle tracks the new video gets: all, only the new ones,
  // or chosen languages. value and onChange as keepSubtitles holds it.
  function keep(info, { value = "all", onChange = () => {}, extra = [] } = {}) {
    const mode = value === "all" || value === "new" ? value : "pick";
    let picked = mode === "pick" ? value : "";
    const which = h("div", { hidden: mode !== "pick" || null });
    const send = (m) => onChange(m === "pick" ? (picked || "new") : m);
    const top = chips([
      { value: "all", label: T("Keep all") },
      { value: "new", label: T("Only the new ones") },
      { value: "pick", label: T("Choose languages") },
    ], { value: [mode], onChange: ([m]) => { which.hidden = m !== "pick"; send(m); } });
    which.append(langs(info, { value: picked, extra, onChange: (v) => { picked = v; send("pick"); } }));
    return h("div", {}, top, which);
  }

  return { chips, langs, keep, name, list, COMMON };
})();
