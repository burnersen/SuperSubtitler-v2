// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only
//
// The look everyone chooses for themselves (Appearance): the size of the
// whole page, the theme, an accent colour, the top bar and the corners.
// Kept in this browser. This file loads before the page is painted and
// puts the look in place at once. Adapted from CryptBridge-v2 (look.js).
"use strict";

const Look = (() => {
  const root = document.documentElement;
  const FIELDS = { theme: ["", "light", "dark", "black"], bar: ["", "dark"], corners: ["", "soft", "square"] };
  // The accent colours to click; "" is the navy the program comes with.
  const NAVY = "#1c3f78";
  const colours = () => [["", T("Blue")], ["#0f766e", T("Teal")], ["#2e7d32", T("Green")], ["#6d3fc4", T("Violet")], ["#c2185b", T("Pink")], ["#b3261e", T("Red")], ["#c2570c", T("Orange")], ["#4b5563", T("Grey")]];
  const MIN = 70, MAX = 150;

  const read = (key) => { try { return localStorage.getItem("ssv2." + key); } catch (e) { return null; } };
  const write = (key, value) => { try { localStorage.setItem("ssv2." + key, value); } catch (e) { /* private mode: only until the page closes */ } };

  // clean keeps only values this page knows.
  function clean(raw) {
    const l = { theme: "", accent: "", bar: "", corners: "" };
    if (!raw || typeof raw !== "object") return l;
    for (const k of Object.keys(FIELDS)) if (FIELDS[k].includes(raw[k])) l[k] = raw[k];
    if (/^#[0-9a-f]{6}$/.test(raw.accent || "")) l.accent = raw.accent;
    return l;
  }
  function stored() { try { return JSON.parse(read("look") || "null"); } catch (e) { return null; } }

  let look = clean(stored());
  look.theme = root.dataset.theme || ""; // the cookie the program read is what this page shows
  let scale = Math.min(MAX, Math.max(MIN, parseInt(read("scale"), 10) || 100));

  // ---------- colours ----------

  const rgb = (hex) => [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16));
  const hex = (c) => "#" + c.map((v) => Math.round(v).toString(16).padStart(2, "0")).join("");
  const mix = (a, b, t) => a.map((v, i) => v + (b[i] - v) * t);
  function luminance(c) {
    const [r, g, b] = c.map((v) => { v /= 255; return v <= 0.04045 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4); });
    return 0.2126 * r + 0.7152 * g + 0.0722 * b;
  }
  function contrast(a, b) {
    const x = luminance(a), y = luminance(b);
    return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);
  }
  // toward moves colour c step by step to the colour to until it stands
  // out from against by at least ratio.
  function toward(c, to, against, ratio) {
    for (let t = 0; t <= 1; t += 0.05) {
      const m = mix(c, to, t);
      if (contrast(m, against) >= ratio) return m;
    }
    return to;
  }
  const WHITE = [255, 255, 255], BLACK = [0, 0, 0], INK = [27, 35, 51], CARD_DARK = [24, 33, 51];
  const on = (c) => (contrast(c, WHITE) >= 3 ? "#ffffff" : hex(INK));

  // The colours made of the accent: for light and dark themes, readable
  // on their ground whatever colour was picked.
  function palette(accent) {
    const a = rgb(accent);
    const light = toward(a, BLACK, WHITE, 3), dark = toward(a, WHITE, CARD_DARK, 3);
    return {
      "--a-l": hex(light), "--a-l2": hex(mix(light, BLACK, 0.15)), "--a-lt": hex(toward(a, BLACK, WHITE, 5)), "--a-on-l": on(light),
      "--a-d": hex(dark), "--a-d2": hex(mix(dark, WHITE, 0.15)), "--a-dt": hex(toward(a, WHITE, CARD_DARK, 6)), "--a-on-d": on(dark),
      "--bar-accent": hex(toward(a, BLACK, WHITE, 4.5)),
    };
  }

  // ---------- putting it in place ----------

  function apply() {
    const z = scale / 100;
    root.style.zoom = scale === 100 ? "" : String(z);
    root.style.setProperty("--zoom", String(z));
    const vars = look.accent ? palette(look.accent) : {};
    for (const name of ["--a-l", "--a-l2", "--a-lt", "--a-on-l", "--a-d", "--a-d2", "--a-dt", "--a-on-d", "--bar-accent"]) {
      if (vars[name]) root.style.setProperty(name, vars[name]); else root.style.removeProperty(name);
    }
    const set = (key, value) => { if (value) root.dataset[key] = value; else delete root.dataset[key]; };
    set("accent", look.accent ? "1" : "");
    set("bar", look.bar);
    set("corners", look.corners);
    const meta = document.querySelector('meta[name="theme-color"]');
    if (meta) meta.content = (root.dataset.theme === "black" || look.bar === "dark") ? (root.dataset.theme === "black" ? "#000000" : "#161b26") : (vars["--bar-accent"] || NAVY);
  }

  function setTheme(t) {
    if (t) root.dataset.theme = t; else delete root.dataset.theme;
    document.cookie = "ssv2_theme=" + t + "; path=/; max-age=34560000; samesite=strict";
  }

  /** Changes parts of the look, shows them at once and keeps them. */
  function change(patch) {
    look = clean(Object.assign({}, look, patch));
    if ("theme" in patch) setTheme(look.theme);
    apply();
    write("look", JSON.stringify(look));
  }

  function setScale(n) {
    scale = Math.min(MAX, Math.max(MIN, Math.round(n)));
    write("scale", String(scale));
    apply();
  }

  // ---------- the dialog ----------

  function open() {
    const { h, openDialog, closeDialog } = UI;
    const select = (key, names) => {
      const s = h("select", {}, FIELDS[key].map((v, i) => h("option", { value: v, selected: look[key] === v, text: names[i] })));
      s.addEventListener("change", () => change({ [key]: s.value }));
      return s;
    };
    const field = (label, control) => h("label", { class: "field" }, h("span", { text: label }), control);

    const percent = h("output", { class: "look-percent", text: scale + " %" });
    const slider = h("input", { type: "range", min: String(MIN), max: String(MAX), step: "5", value: String(scale), "aria-label": T("Size of the page") });
    slider.addEventListener("input", () => { percent.textContent = slider.value + " %"; });
    // Only when the slider is let go: a page that grows under the mouse moves the slider away from it.
    slider.addEventListener("change", () => setScale(Number(slider.value)));

    const picker = h("input", { type: "color", class: "look-picker", "aria-label": T("A colour of your own"), title: T("A colour of your own") });
    const swatches = h("div", { class: "look-swatches" });
    const showAccent = () => {
      [...swatches.querySelectorAll("button")].forEach((b) => b.classList.toggle("on", b.dataset.colour === look.accent));
      picker.value = look.accent || NAVY;
      picker.classList.toggle("on", !!look.accent && !colours().some((c) => c[0] === look.accent));
    };
    for (const [value, name] of colours()) {
      const b = h("button", { type: "button", class: "look-swatch", title: name, "aria-label": name, "data-colour": value });
      b.style.setProperty("background", value || NAVY);
      b.addEventListener("click", () => { change({ accent: value }); showAccent(); });
      swatches.append(b);
    }
    picker.addEventListener("input", () => { change({ accent: picker.value.toLowerCase() }); showAccent(); });
    swatches.append(picker);
    showAccent();

    const reset = h("button", { type: "button", class: "ghost", text: T("Back to the standard") });
    reset.addEventListener("click", () => {
      change({ theme: "", accent: "", bar: "", corners: "" });
      setScale(100);
      closeDialog();
      open();
    });

    openDialog(h("div", {},
      h("h2", { text: T("Appearance") }),
      h("div", { class: "field" }, h("span", { text: T("Size of the page") }),
        h("div", { class: "look-scale" }, slider, percent),
        h("span", { class: "hint", text: T("Larger or smaller, as it suits this screen.") })),
      h("div", { class: "field" }, h("span", { text: T("Accent colour") }), swatches),
      h("div", { class: "grid2" },
        field(T("Look"), select("theme", [T("Like the system"), T("Light"), T("Dark"), T("Black")])),
        field(T("Top bar"), select("bar", [T("In the accent colour"), T("Dark")]))),
      h("div", { class: "grid2" },
        field(T("Corners"), select("corners", [T("Round"), T("Slightly round"), T("Square")])), h("span")),
      h("p", { class: "hint", text: T("Kept in this browser.") }),
      h("div", { class: "dialog-buttons" }, reset, h("button", { type: "button", class: "primary", text: T("Done"), onclick: closeDialog }))));
  }

  apply();
  return { open, change, setScale };
})();
