// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only
//
// The main view: first use, downloads, the watched folder and the queue.
// The page asks the program for its state every second while something
// runs, every few seconds otherwise.
"use strict";

const App = (() => {
  const { el, h, icon, get, post, toast } = UI;
  let info = null;
  let timer = 0;
  let last = null;
  const stopping = new Set(); // jobs whose Stop was pressed: the button says so until they end
  let setupStopping = false;

  const STAGES = {
    prepare: "Getting the speech engine ready",
    detect: "Listening to track {n} of {m}",
    extract: "Reading the sound of track {a}",
    transcribe: "Writing down track {a} ({lang})",
    translate: "Translating the subtitles into {lang}",
    write: "Writing the video with the subtitles",
    done: "Done",
  };

  function stageText(j, dl) {
    if (j.stage === "prepare" && dl && dl.what) {
      return T("Downloading {what}", { what: T(dl.what) });
    }
    return T(STAGES[j.stage] || "Working …", { n: j.track, m: j.tracks, a: j.audio, lang: j.lang ? Browse.langName(info, j.lang) : "" });
  }

  function badge(state) {
    const map = {
      waiting: ["wait", "Waiting"], running: ["run", "Working"], done: ["ok", "Done"],
      skipped: ["ok", "Had subtitles"], failed: ["bad", "Failed"], cancelled: ["wait", "Stopped"],
    };
    const [cls, text] = map[state] || ["wait", state];
    return h("span", { class: "badge " + cls, text: T(text) });
  }

  function showIn(path) {
    post("/api/show", { path }).catch((err) => toast(T(err.msg) + (err.hint ? "\n" + T(err.hint) : ""), true));
  }

  function jobItem(j, dl) {
    const audio = /\.(mp3|m4a|wav|flac|aac|ogg|opus|m4b|wma|mka)$/i.test(j.name);
    const ico = j.state === "done" || j.state === "skipped" ? "check" : j.state === "failed" ? "x" : j.state === "running" ? "wave" : (audio ? "music" : "film");
    const buttons = h("div", { class: "job-buttons" });
    if (j.state === "waiting" || j.state === "running") {
      const halting = stopping.has(j.id);
      buttons.append(h("button", { type: "button", class: "ghost", disabled: halting, text: halting ? T("Stopping …") : j.state === "running" ? T("Stop") : T("Remove"),
        onclick: () => { stopping.add(j.id); post("/api/jobs/cancel", { id: j.id }).then(refresh); } }));
    } else {
      buttons.append(h("button", { type: "button", class: "ghost", text: T("Do again"), onclick: () => post("/api/jobs/retry", { id: j.id }).then(refresh) }));
    }
    const line = h("div", { class: "job-line" }, badge(j.state));
    if (j.watched) line.append(h("span", { class: "badge", text: T("watched folder") }));
    if (j.opts && j.opts.translate) line.append(h("span", { class: "badge", text: T("in English") }));
    if (j.opts && j.opts.music) line.append(h("span", { class: "badge", text: T("music") }));
    if (j.opts && j.opts.fromSub) line.append(h("span", { class: "badge", text: T("from subtitles") }));
    if (j.resumed && (j.state === "waiting" || j.state === "running")) line.append(h("span", { class: "badge", text: T("goes on after a restart") }));
    if (j.opts && j.opts.to) line.append(h("span", { class: "badge", text: T("also {langs}", { langs: j.opts.to }) }));
    if (j.state === "running") {
      line.append(h("span", { class: "muted", text: stageText(j, dl) }));
      if (j.started) line.append(h("span", { class: "muted", text: T("for {t}", { t: UI.duration((Date.now() - Date.parse(j.started)) / 1000) }) }));
    }
    if (j.state === "done" && j.started && j.ended) line.append(h("span", { class: "muted", text: T("in {t}", { t: UI.duration((Date.parse(j.ended) - Date.parse(j.started)) / 1000) }) }));

    const li = h("li", { class: "card job " + j.state },
      h("div", { class: "job-icon" }, icon(ico)),
      h("div", {}, h("div", { class: "job-name", text: j.name }), h("div", { class: "job-folder", text: j.folder }), line),
      buttons);
    if (j.state === "running") {
      let pc = j.percent || 0;
      const unknown = j.stage === "prepare" && !(dl && dl.total);
      if (j.stage === "prepare" && dl && dl.total) pc = (dl.done * 100) / dl.total;
      const bar = h("div", { class: "bar" + (unknown ? " unknown" : "") + (j.stage === "transcribe" ? " amber" : "") }, h("div", { class: "bar-fill" }));
      if (!unknown) bar.firstChild.style.setProperty("width", Math.min(100, Math.max(2, pc)).toFixed(1) + "%");
      li.append(bar);
    }
    const files = [...(j.subtitles || []), ...(j.texts || []), j.video].filter(Boolean);
    if (files.length && (j.state === "done" || j.state === "skipped")) {
      li.append(h("ul", { class: "job-results" }, files.map((f) => h("li", {}, icon(/\.(srt|txt)$/.test(f) ? "check" : "film"),
        h("span", { class: "file", text: f.split(/[\\/]/).pop() }),
        h("button", { type: "button", class: "link", text: T("Show"), onclick: () => showIn(f) })))));
    }
    if (j.notes && j.notes.length) li.append(h("div", { class: "ok-box", text: j.notes.map((n) => T(n)).join("\n") }));
    if (j.error) {
      // Quiet: one line in the job, the hint below it, no red box.
      li.append(h("div", { class: "job-error" }, h("p", { class: "msg", text: T(j.error.msg || "Something went wrong.") }),
        j.error.hint ? h("p", { class: "hint", text: T(j.error.hint) }) : null,
        h("p", { class: "report-links" },
          h("button", { type: "button", class: "link", text: T("Copy the error report"), onclick: () => report(j.id, false) }), " · ",
          h("button", { type: "button", class: "link", text: T("Save it as a file"), onclick: () => report(j.id, true) }))));
    }
    return li;
  }

  // report copies the error report (version, settings, the video, the end
  // of the log file) to the clipboard, or saves it as a file, to send on.
  async function report(id, asFile) {
    let text;
    try {
      const r = await fetch("/api/report" + (id ? "?id=" + id : ""), { credentials: "same-origin" });
      if (!r.ok) throw new Error(String(r.status));
      text = await r.text();
    } catch (err) { toast(T("The error report could not be made."), true); return; }
    if (!asFile) {
      try { await navigator.clipboard.writeText(text); toast(T("Error report copied. Paste it into the chat.")); return; } catch (err) { /* no clipboard here: saved as a file instead */ }
    }
    const a = h("a", { href: URL.createObjectURL(new Blob([text], { type: "text/plain" })), download: "supersubtitler-v2-report.txt" });
    document.body.append(a);
    a.click();
    a.remove();
    toast(T("Error report saved (supersubtitler-v2-report.txt in your downloads)."));
  }

  // A short sound when a video is done (two tones up) or failed (two
  // down), and a message of the browser when the page is not in front.
  let seen = null; // job id -> state at the last look
  function chime(bad) {
    try {
      const c = new AudioContext();
      (bad ? [440, 330] : [660, 880]).forEach((f, i) => {
        const o = c.createOscillator(), g = c.createGain(), t = c.currentTime + i * 0.18;
        o.frequency.value = f;
        g.gain.setValueAtTime(0.0001, t);
        g.gain.exponentialRampToValueAtTime(0.2, t + 0.02);
        g.gain.exponentialRampToValueAtTime(0.0001, t + 0.35);
        o.connect(g).connect(c.destination);
        o.start(t);
        o.stop(t + 0.4);
      });
      setTimeout(() => c.close(), 1500);
    } catch (e) { /* no sound on this browser */ }
  }
  function tellEnded(s) {
    const before = seen;
    seen = new Map(s.jobs.map((j) => [j.id, j.state]));
    if (!before) return;
    const ended = s.jobs.filter((j) => (j.state === "done" || j.state === "failed") && ["running", "waiting"].includes(before.get(j.id)));
    if (!ended.length) return;
    const bad = ended.find((j) => j.state === "failed");
    chime(!!bad);
    if (document.hidden && "Notification" in window && Notification.permission === "granted") {
      const j = bad || ended[0];
      const left = s.jobs.filter((x) => x.state === "waiting" || x.state === "running").length;
      try {
        new Notification(bad ? T("Not done: {name}", { name: j.name }) : T("Subtitles ready: {name}", { name: j.name }), {
          body: left ? T("{n} more in the queue", { n: left }) : T("The queue is done."), icon: "/assets/icon.svg", tag: "ssv2-" + j.id,
        });
      } catch (e) { /* some browsers allow messages only from a service worker */ }
    }
  }

  function render(s) {
    last = s;
    tellEnded(s);
    const missing = s.missing.names.length > 0 && !s.setup.running;
    el("first").hidden = !missing;
    if (missing) {
      el("first-text").textContent = T("Needed once: {what}, together {size}. It is downloaded by itself with the first video, or now.",
        { what: s.missing.names.map((n) => T(n)).join(", "), size: UI.size(s.missing.bytes) });
    }
    const dl = s.download;
    el("download").hidden = !(dl && dl.what) && !s.setup.running;
    // Stop: the "download now" of the page stops here, a video stops at its own button.
    if (!s.setup.running) setupStopping = false;
    el("btn-setup-stop").hidden = !s.setup.running;
    el("btn-setup-stop").disabled = setupStopping;
    el("btn-setup-stop").textContent = setupStopping ? T("Stopping …") : T("Stop");
    if (s.setup.running && !(dl && dl.what)) {
      el("download-what").textContent = T("Checking the files of the speech engine …");
      el("download-size").textContent = "";
      el("download-fill").style.setProperty("width", "2%");
    }
    if (dl && dl.what) {
      el("download-what").textContent = dl.total > 0 && dl.done >= dl.total
        ? T("Unpacking {what} …", { what: T(dl.what) })
        : T("Downloading {what}", { what: T(dl.what) });
      el("download-size").textContent = dl.total > 0 ? UI.size(dl.done) + " / " + UI.size(dl.total) : UI.size(dl.done);
      el("download-fill").style.setProperty("width", (dl.total > 0 ? (dl.done * 100) / dl.total : 30).toFixed(1) + "%");
    }
    UI.showError(el("setup-error"), s.setup.error || null);

    const chip = el("watch-chip");
    chip.replaceChildren(h("span", { class: "dot" }));
    chip.className = "chip" + (s.watch.folder && !s.watch.problem ? " on" : s.watch.problem ? " bad" : "");
    chip.append(s.watch.folder
      ? (s.watch.problem ? T(s.watch.problem) + ": " + s.watch.folder : T("Watched folder: {f}", { f: s.watch.folder }))
      : T("Watched folder: off"));
    const out = s.outputs;
    el("output-chip").textContent = (out.srtOnly ? T("Results: .srt files") : T("Results: .srt and {c}", { c: out.container.toUpperCase() }))
      + (out.folder ? " · " + out.folder : " · " + T("next to the video"));

    el("empty").hidden = s.jobs.length > 0;
    el("queue").hidden = s.jobs.length === 0;
    const order = { running: 0, waiting: 1 };
    const jobs = [...s.jobs].sort((a, b) => ((order[a.state] ?? 2) - (order[b.state] ?? 2)) || (order[a.state] !== undefined ? a.id - b.id : b.id - a.id));
    for (const id of stopping) if (!s.jobs.some((j) => j.id === id && (j.state === "running" || j.state === "waiting"))) stopping.delete(id);
    el("jobs").replaceChildren(...jobs.map((j) => jobItem(j, dl)));
    el("btn-clear").hidden = !s.jobs.some((j) => !["running", "waiting"].includes(j.state));

    const busy = s.jobs.some((j) => j.state === "running" || j.state === "waiting");
    document.title = busy ? "⏳ SuperSubtitler-v2" : "SuperSubtitler-v2";
  }

  async function refresh() {
    clearTimeout(timer);
    let next = 4000;
    try {
      const s = await get("/api/state");
      render(s);
      if (s.setup.running || (s.download && s.download.what) || s.jobs.some((j) => j.state === "running" || j.state === "waiting")) next = 1000;
    } catch (err) {
      toast(T(err.msg), true);
      next = 5000;
    }
    timer = setTimeout(refresh, next);
  }

  // showLink gives the address with the key, for another browser on this
  // computer (the page works only where it was opened with the key).
  async function showLink() {
    let r;
    try { r = await get("/api/link"); } catch (err) { toast(T(err.msg), true); return; }
    const field = h("input", { type: "text", readonly: true, value: r.url, spellcheck: "false" });
    const copy = h("button", { type: "button", class: "primary", text: T("Copy") });
    copy.addEventListener("click", async () => {
      field.select();
      try { await navigator.clipboard.writeText(r.url); } catch (e) { document.execCommand("copy"); }
      toast(T("Copied. Paste it into the other browser."));
    });
    UI.openDialog([
      h("h2", { text: T("Open in another browser") }),
      h("p", { text: T("Paste this address into any browser on this computer. Keep it to yourself: whoever has it can use the program.") }),
      field,
      h("div", { class: "dialog-buttons" }, h("button", { type: "button", class: "ghost", text: T("Close"), onclick: UI.closeDialog }), copy),
    ]);
    field.select();
  }

  async function start() {
    I18N.apply();
    try { info = await get("/api/info"); } catch (err) { toast(T(err.msg), true); return; }
    el("footer").textContent = "SuperSubtitler-v2 " + info.version + " · whisper.cpp " + info.engine + " · FFmpeg " + info.ffmpeg + " · " + info.platform;
    const add = () => Browse.open(info);
    Drop.init(info);
    el("btn-add").addEventListener("click", add);
    el("btn-add-2").addEventListener("click", add);
    el("btn-settings").addEventListener("click", () => Settings.open(info));
    el("btn-look").addEventListener("click", Look.open);
    el("watch-chip").addEventListener("click", () => Settings.open(info));
    el("btn-clear").addEventListener("click", () => post("/api/jobs/clear").then(refresh));
    el("btn-setup-stop").addEventListener("click", () => (setupStopping = true) && post("/api/setup/cancel").then(refresh).catch((err) => toast(T(err.msg), true)));
    el("btn-update").addEventListener("click", () => Update.open(info));
    el("btn-link").addEventListener("click", showLink);
    el("btn-report").addEventListener("click", () => report(0, false));
    Update.check();
    el("btn-setup").addEventListener("click", () => post("/api/setup").then(refresh).catch((err) => toast(T(err.msg), true)));
    el("btn-quit").addEventListener("click", async () => {
      const busy = last && last.jobs.some((j) => j.state === "running" || j.state === "waiting");
      const ok = await UI.confirmDialog(T("Quit SuperSubtitler-v2?"), busy ? T("A video is being worked on; it stops and goes on by itself at the next start.") : T("The page stops working until the program is started again."), T("Quit"), busy);
      if (!ok) return;
      await post("/api/quit").catch(() => {});
      clearTimeout(timer);
      document.body.replaceChildren(h("main", { class: "content" }, h("div", { class: "empty card" }, h("h1", { text: T("SuperSubtitler-v2 has ended.") }), h("p", { class: "muted", text: T("You can close this page.") }))));
    });
    document.querySelectorAll("[data-lang]").forEach((a) => a.addEventListener("click", (e) => {
      e.preventDefault();
      I18N.set(a.dataset.lang);
      if (last) render(last);
    }));
    refresh();
  }

  document.addEventListener("DOMContentLoaded", start);
  // The settings the Add dialog starts from: what is set there counts, the
  // dialog only overrides it for these videos.
  return { refresh, translateTo: () => (last && last.translateTo) || "", keepSubtitles: () => (last && last.keepSubtitles) || "all", model: () => (last && last.model) || "",
    format: () => (last && last.format) || "mkv", other: () => !last || last.other !== false, original: () => !last || last.original !== false };
})();
