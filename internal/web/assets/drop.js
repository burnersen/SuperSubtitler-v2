// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only
//
// Videos and recordings dragged onto the page, also whole folders. The
// browser does not tell the page where a dropped file lies, so a copy goes
// to the program (on this computer, nothing leaves it), then "Add videos"
// opens with these files chosen. Their results go to the output folder of
// the settings, else Documents/SuperSubtitler-v2.
"use strict";

const Drop = (() => {
  const { h, icon, toast } = UI;
  let info = null;
  let depth = 0;
  let busy = false;
  const overlay = h("div", { class: "drop-overlay", hidden: true },
    h("div", { class: "drop-box" }, icon("film"), h("p", { text: T("Drop videos and recordings here") })));

  const hasFiles = (e) => e.dataTransfer && [...e.dataTransfer.types].includes("Files");
  const takes = (name) => {
    const n = name.toLowerCase();
    return !n.startsWith(".") && !n.includes(".subbed.") && info.extensions.some((x) => n.endsWith(x));
  };

  // collect walks the dropped items: files, and the files of folders.
  async function collect(dt) {
    const out = [];
    const entries = [...dt.items].map((i) => (i.webkitGetAsEntry ? i.webkitGetAsEntry() : null)).filter(Boolean);
    if (!entries.length) return [...dt.files].map((f) => ({ file: f, rel: f.name }));
    async function walk(entry) {
      if (entry.isFile) {
        if (takes(entry.name)) out.push({ file: await new Promise((ok, bad) => entry.file(ok, bad)), rel: entry.fullPath.replace(/^\//, "") });
        return;
      }
      const reader = entry.createReader();
      for (;;) {
        const batch = await new Promise((ok, bad) => reader.readEntries(ok, bad));
        if (!batch.length) break;
        for (const e of batch) await walk(e);
      }
    }
    for (const e of entries) await walk(e);
    return out;
  }

  function send(item, batch, progress) {
    return new Promise((ok, bad) => {
      const x = new XMLHttpRequest();
      x.open("POST", "/api/upload?batch=" + batch + "&name=" + encodeURIComponent(item.rel));
      x.setRequestHeader("Content-Type", "application/octet-stream");
      x.setRequestHeader("X-Ssv2-Drop", "1");
      x.upload.onprogress = (e) => { if (e.lengthComputable) progress(e.loaded); };
      x.onload = () => {
        let data = null;
        try { data = JSON.parse(x.responseText); } catch (e) { /* not JSON */ }
        if (x.status === 200 && data) ok(data);
        else bad((data && data.error) || { msg: T("Copying failed") });
      };
      x.onerror = () => bad({ msg: T("Copying failed") });
      x.onabort = () => bad(null);
      send.current = x;
      x.send(item.file);
    });
  }

  async function dropped(dt) {
    if (busy) { toast(T("Still copying the files of before.")); return; }
    const items = (await collect(dt)).filter((i) => takes(i.rel.split("/").pop()));
    if (!items.length) { toast(T("No videos or recordings in what was dropped."), true); return; }
    busy = true;
    const batch = Date.now().toString(36) + Math.random().toString(36).slice(2, 8);
    const total = items.reduce((n, i) => n + i.file.size, 0);
    let done = 0;
    const what = h("span", {});
    const bar = h("div", { class: "bar" }, h("div", { class: "bar-fill" }));
    let stopped = false;
    const stop = h("button", { type: "button", class: "ghost", text: T("Stop"), onclick: () => { stopped = true; if (send.current) send.current.abort(); } });
    const box = h("div", { class: "drop-progress" }, h("div", { class: "row" }, h("span", { class: "spinner" }), what, stop), bar);
    document.body.append(box);
    const paths = [];
    let res = null;
    try {
      for (const [k, item] of items.entries()) {
        what.textContent = T("Copying {name} ({n} of {m}) …", { name: item.rel.split("/").pop(), n: k + 1, m: items.length });
        res = await send(item, batch, (loaded) => {
          bar.firstChild.style.width = Math.max(2, (100 * (done + loaded)) / Math.max(1, total)).toFixed(1) + "%";
        });
        done += item.file.size;
        paths.push(res.path);
      }
    } catch (err) {
      if (!stopped && err) toast(T(err.msg), true);
      paths.length = 0;
    } finally {
      box.remove();
      busy = false;
    }
    if (!paths.length) return;
    // Every file of one drop lies below one folder: the dialog opens there.
    Browse.open(info, { dir: res.dir, paths, results: res.results });
  }

  function init(i) {
    info = i;
    document.body.append(overlay);
    addEventListener("dragenter", (e) => { if (!hasFiles(e)) return; e.preventDefault(); depth++; overlay.hidden = false; });
    addEventListener("dragleave", (e) => { if (!hasFiles(e)) return; depth = Math.max(0, depth - 1); if (!depth) overlay.hidden = true; });
    addEventListener("dragover", (e) => { if (!hasFiles(e)) return; e.preventDefault(); e.dataTransfer.dropEffect = "copy"; });
    addEventListener("drop", (e) => {
      if (!hasFiles(e)) return;
      e.preventDefault();
      depth = 0;
      overlay.hidden = true;
      dropped(e.dataTransfer);
    });
  }

  return { init };
})();
