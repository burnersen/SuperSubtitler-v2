// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only
//
// "Update": asks GitHub for the newest release; one click downloads it,
// checks its checksum, swaps it in and starts it. The page waits for the
// new version to answer and then loads itself again.
"use strict";

const Update = (() => {
  const { el, h, get, post, errorBox, openDialog, closeDialog } = UI;

  function verdict(u) {
    if (u.install) return T("Version {new} is available (you have {cur}).", { new: u.latest, cur: u.current });
    if (u.current === "dev") return T("This is a version built by hand; it is not updated.");
    return T("You have the newest version ({v}).", { v: u.current });
  }

  // check runs once when the page opens: a dot on the button if there is news.
  async function check() {
    try {
      const u = await get("/api/update");
      el("update-dot").hidden = !u.install;
    } catch (err) { /* offline: no dot */ }
  }

  async function open(info) {
    const body = h("div", {}, h("p", { class: "muted" }, h("span", { class: "spinner" }), " ", T("Looking for the newest version …")));
    const buttons = h("div", { class: "dialog-buttons" }, h("button", { type: "button", class: "ghost", text: T("Close"), onclick: closeDialog }));
    openDialog([h("h2", { text: T("Update") }), body, buttons]);
    let u;
    try { u = await get("/api/update"); } catch (err) { body.replaceChildren(errorBox(err)); return; }
    el("update-dot").hidden = !u.install;
    const notes = h("a", { href: u.notes, target: "_blank", rel: "noopener", text: T("What is new (release notes)") });
    body.replaceChildren(h("p", { text: verdict(u) }), h("p", {}, notes));
    if (u.state && u.state.running) return follow(info, body, buttons);
    if (!u.install) return;
    body.append(h("p", { class: "hint", text: T("The new version is downloaded, checked and started by itself. The page loads again when it is there; it takes about a minute.") }));
    const go = h("button", { type: "button", class: "primary", text: T("Install version {v}", { v: u.latest }) });
    go.addEventListener("click", async () => {
      go.disabled = true;
      try { await post("/api/update/install"); } catch (err) { body.append(errorBox(err)); go.disabled = false; return; }
      follow(info, body, buttons);
    });
    buttons.append(go);
  }

  // follow shows the steps and loads the page when the new version answers.
  function follow(info, body, buttons) {
    const step = h("span", { text: T("Looking for the newest version") });
    body.replaceChildren(h("p", { class: "row" }, h("span", { class: "spinner" }), step));
    buttons.replaceChildren();
    const started = Date.now();
    const tick = async () => {
      let st = null;
      try { st = await get("/api/update/state"); } catch (err) { st = null; }
      if (st && st.version !== info.version) { location.reload(); return; }
      if (st && st.state.error) {
        body.replaceChildren(errorBox(st.state.error));
        buttons.replaceChildren(h("button", { type: "button", class: "ghost", text: T("Close"), onclick: closeDialog }));
        return;
      }
      if (st && st.state.step) step.textContent = T(st.state.step);
      if (!st) step.textContent = T("Starting the new version");
      if (Date.now() - started > 180000) {
        body.replaceChildren(errorBox({ msg: "The new version does not answer.", hint: "Start SuperSubtitler-v2 again from the menu; the new version is installed." }));
        return;
      }
      setTimeout(tick, 1000);
    };
    setTimeout(tick, 800);
  }

  return { open, check };
})();
