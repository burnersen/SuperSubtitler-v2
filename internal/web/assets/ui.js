// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only
//
// Small tools every part of the page uses: building elements (text only
// through textContent, kit 13 G8), calling the program, errors, toasts,
// dialogs, sizes. Adapted from CryptBridge-v2 (ui.js).
"use strict";

const UI = (() => {
  const el = (id) => document.getElementById(id);

  // h("button", { class: "ghost", onclick: fn }, "text", child...)
  function h(tag, attrs, ...children) {
    const e = document.createElement(tag);
    for (const [k, v] of Object.entries(attrs || {})) {
      if (v === undefined || v === null || v === false) continue;
      if (k.startsWith("on") && typeof v === "function") e.addEventListener(k.slice(2), v);
      else if (k === "class") e.className = v;
      else if (k === "text") e.textContent = v;
      else if (v === true) e.setAttribute(k, "");
      else e.setAttribute(k, String(v));
    }
    for (const c of children.flat()) {
      if (c === null || c === undefined || c === false) continue;
      e.append(c instanceof Node ? c : document.createTextNode(String(c)));
    }
    return e;
  }

  // A symbol from the few lines below (stroke paths, 24 x 24).
  const ICONS = {
    film: "M4 5h16v14H4zM8 5v14M16 5v14M4 9h4M4 15h4M16 9h4M16 15h4",
    music: "M9 18V5l12-2v13M9 18a3 3 0 1 1-6 0 3 3 0 0 1 6 0zM21 16a3 3 0 1 1-6 0 3 3 0 0 1 6 0z",
    folder: "M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z",
    check: "M5 12l5 5 9-10",
    x: "M6 6l12 12M18 6L6 18",
    clock: "M12 7v5l3 2M21 12a9 9 0 1 1-18 0 9 9 0 0 1 18 0z",
    wave: "M3 12h2M7 8v8M11 5v14M15 9v6M19 11v2",
    up: "M12 19V5M5 12l7-7 7 7",
    eye: "M2 12s4-7 10-7 10 7 10 7-4 7-10 7S2 12 2 12zM12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6z",
  };
  function icon(name) {
    const ns = "http://www.w3.org/2000/svg";
    const s = document.createElementNS(ns, "svg");
    s.setAttribute("viewBox", "0 0 24 24");
    s.setAttribute("class", "icon");
    const p = document.createElementNS(ns, "path");
    p.setAttribute("d", ICONS[name] || "");
    s.append(p);
    return s;
  }

  // An error from the program: { msg, hint } with English source texts.
  class ApiError extends Error {
    constructor(status, body) {
      const e = (body && body.error) || {};
      super(e.msg || "Something went wrong.");
      this.status = status;
      this.msg = e.msg || "Something went wrong.";
      this.hint = e.hint || "";
    }
  }

  async function call(method, path, body, signal) {
    const opt = { method, headers: {}, credentials: "same-origin", signal };
    if (body !== undefined) {
      opt.headers["Content-Type"] = "application/json";
      opt.body = JSON.stringify(body);
    }
    let resp;
    try {
      resp = await fetch(path, opt);
    } catch (err) {
      if (signal && signal.aborted) throw new ApiError(0, { error: { msg: "Stopped." } });
      throw new ApiError(0, { error: { msg: "The program does not answer.", hint: "Check that SuperSubtitler-v2 is still running, or start it again." } });
    }
    let data = null;
    try { data = await resp.json(); } catch (err) { data = null; }
    if (resp.status === 403) throw new ApiError(403, { error: { msg: "The program was started again.", hint: "Open the page with the link the program shows, or start it again from the menu." } });
    if (!resp.ok) throw new ApiError(resp.status, data);
    return data;
  }
  const get = (path, params) => call("GET", params ? path + "?" + new URLSearchParams(params) : path);
  const post = (path, body, signal) => call("POST", path, body || {}, signal);

  // Shows an error as the house style wants it: message bold, hint below.
  function showError(box, err) {
    box.replaceChildren();
    if (!err) { box.hidden = true; return; }
    box.append(h("p", { class: "msg", text: T(err.msg || "Something went wrong.") }));
    if (err.hint) box.append(h("p", { class: "hint", text: T(err.hint) }));
    box.hidden = false;
    if (!(err instanceof ApiError) && err.stack) console.error(err);
  }
  const errorBox = (err) => { const b = h("div", { class: "error-box" }); showError(b, err); return b; };

  let toastTimer = 0;
  function toast(text, bad) {
    const t = el("toast");
    t.textContent = text;
    t.className = "toast" + (bad ? " bad" : "");
    t.hidden = false;
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => { t.hidden = true; }, 3200);
  }

  // Dialogs: one at a time.
  let dialogClose = null;
  function openDialog(build, opts) {
    const d = el("dialog");
    d.className = "dialog" + (opts && opts.wide ? " wide" : "");
    d.replaceChildren(...[].concat(build).filter((x) => x !== null && x !== undefined && x !== false));
    el("overlay").hidden = false;
    dialogClose = (opts && opts.onClose) || null;
    const first = d.querySelector("button.primary, input:not([hidden]), select");
    if (first) first.focus();
  }
  function closeDialog() {
    el("overlay").hidden = true;
    el("dialog").replaceChildren();
    const cb = dialogClose;
    dialogClose = null;
    if (cb) cb();
  }
  const dialogOpen = () => !el("overlay").hidden;

  function confirmDialog(title, text, yes, danger) {
    return new Promise((resolve) => {
      // resolve first: closeDialog runs onClose, which would answer "no".
      const done = (v) => { resolve(v); closeDialog(); };
      openDialog([
        h("h2", { text: title }),
        h("p", { text }),
        h("div", { class: "dialog-buttons" },
          h("button", { type: "button", class: "ghost", onclick: () => done(false), text: T("Cancel") }),
          h("button", { type: "button", class: danger ? "primary danger-bg" : "primary", onclick: () => done(true), text: yes })),
      ], { onClose: () => resolve(false) });
    });
  }

  document.addEventListener("keydown", (e) => { if (e.key === "Escape" && dialogOpen()) closeDialog(); });
  document.addEventListener("click", (e) => { if (e.target === el("overlay")) closeDialog(); });

  function size(b) {
    if (b >= 1 << 30) return (b / (1 << 30)).toFixed(1).replace(".", I18N.lang() === "de" ? "," : ".") + " GB";
    if (b >= 1 << 20) return Math.round(b / (1 << 20)) + " MB";
    return Math.max(1, Math.round(b / 1024)) + " KB";
  }
  function duration(sec) {
    sec = Math.max(0, Math.round(sec));
    const m = Math.floor(sec / 60), s = sec % 60;
    if (m >= 60) return Math.floor(m / 60) + " h " + (m % 60) + " min";
    return m > 0 ? m + " min " + s + " s" : s + " s";
  }

  return { el, h, icon, get, post, showError, errorBox, toast, openDialog, closeDialog, dialogOpen, confirmDialog, size, duration };
})();
