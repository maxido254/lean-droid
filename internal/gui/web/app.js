"use strict";
const token = new URLSearchParams(location.search).get("t") || "";
const $ = (s) => document.querySelector(s);
let state = null;            // last /api/state
let view = "library";
let catalog = [];
let apps = null, appsErr = "";
let storeFilter = "";
let tick = 0, jobSince = 0, jobId = 0, jobTimer = null, lastJobSeen = 0;

function el(tag, attrs, ...kids) {
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (k === "class") e.className = v;
    else if (k.startsWith("on")) e.addEventListener(k.slice(2), v);
    else if (v !== false && v != null) e.setAttribute(k, v === true ? "" : v);
  }
  for (const k of kids.flat()) if (k != null) e.append(k.nodeType ? k : document.createTextNode(k));
  return e;
}

async function api(path, body, opts = {}) {
  const init = { method: body === undefined ? "GET" : "POST", headers: { "X-LD-Token": token } };
  if (body instanceof FormData) init.body = body;
  else if (body !== undefined) { init.headers["Content-Type"] = "application/json"; init.body = JSON.stringify(body); }
  let r;
  try { r = await fetch("/api/" + path, init); }
  catch (_) { throw new Error("Can't reach LeanDroid. It may have closed or crashed: close this window and open LeanDroid again."); }
  let data = null;
  try { data = await r.json(); } catch (_) {}
  if (!r.ok) throw new Error((data && data.error) || r.statusText || "Request failed");
  return data;
}

function toast(msg, kind, action) {
  const t = el("div", { class: "toast" + (kind === "err" ? " err" : "") }, el("span", {}, msg));
  if (action) t.append(el("button", { class: "btn small", onclick: () => { action.fn(); t.remove(); } }, action.label));
  $("#toasts").append(t);
  setTimeout(() => t.remove(), kind === "err" ? 8000 : 4500);
}
const fail = (e) => toast(e.message || String(e), "err");

function modal(build) {
  return new Promise((resolve) => {
    const card = $("#modalCard");
    card.replaceChildren();
    const close = (v) => { $("#modal").hidden = true; resolve(v); };
    build(card, close);
    $("#modal").hidden = false;
  });
}
const confirmBox = (title, msg, okLabel, danger) => modal((card, close) => card.append(
  el("h3", {}, title), el("div", { class: "empty", style: "padding:6px 0;text-align:left" }, msg),
  el("div", { class: "actions" },
    el("button", { class: "btn ghost", onclick: () => close(false) }, "Cancel"),
    el("button", { class: "btn " + (danger ? "danger" : "primary"), onclick: () => close(true) }, okLabel))));

// ---- colours for generated game icons ---------------------------------
function hue(s) { let h = 0; for (const c of s) h = (h * 31 + c.charCodeAt(0)) % 360; return h; }
function icon(name, key) {
  const h = hue(key);
  return el("div", { class: "icon", style: `background:linear-gradient(145deg,hsl(${h} 62% 48%),hsl(${(h + 40) % 360} 58% 34%))` },
    (name.trim()[0] || "?").toUpperCase());
}

// ---- state ------------------------------------------------------------
const st = () => (state ? state.status : { sdk: false, avd: false, running: false, booted: false });
const installed = () => st().sdk && st().avd;
const ready = () => st().running && st().booted;

async function refreshState() {
  try { state = await api("state"); } catch (e) { return; }
  const s = st();
  const pill = $("#pill");
  pill.className = "pill " + (ready() ? "on" : s.running ? "boot" : "off");
  $("#pillText").textContent = ready() ? "Android is running" : s.running ? "Android is starting…" : installed() ? "Android is off" : "Not set up";
  const p = $("#powerBtn");
  p.disabled = state.busy && !s.running;
  if (!installed()) { p.textContent = "Set up"; p.className = "btn primary"; }
  else if (s.running) { p.textContent = "Stop"; p.className = "btn ghost"; }
  else { p.textContent = "Start Android"; p.className = "btn primary"; }
  $("#installBtn").disabled = !ready();
  $("#presetWrap").hidden = s.running;
  $("#gpuWrap").hidden = s.running;
  if (state.busy) watchJob();
  if (view === "library" && ready() && ++tick % 3 === 0) loadApps();
  render();
}

// Terminal-style append: "\r" rewinds to the start of the current line, so
// sdkmanager's single-line progress bar updates in place instead of piling up.
let pendingCR = false;
function appendTerminal(text, chunk) {
  for (const ch of chunk) {
    if (pendingCR) {
      pendingCR = false;
      if (ch !== "\n") text = text.slice(0, text.lastIndexOf("\n") + 1); // bare \r: redraw the line
    }
    if (ch === "\r") pendingCR = true;
    else text += ch;
  }
  return text;
}
// ---- jobs ---------------------------------------------------------------
async function startJob(path, body) {
  try { await api(path, body || {}); jobSince = 0; jobId = 0; pendingCR = false; $("#jobLog").textContent = ""; watchJob(); }
  catch (e) { fail(e); }
}
function watchJob() { if (!jobTimer) { jobTimer = setInterval(pollJob, 700); pollJob(); } }
async function pollJob() {
  let snap;
  try { snap = await api("job?since=" + jobSince); } catch (_) { return; }
  const j = snap.job;
  if (!j) { clearInterval(jobTimer); jobTimer = null; return; }
  if (j.id !== jobId) { jobId = j.id; jobSince = 0; pendingCR = false; $("#jobLog").textContent = ""; snap = await api("job?since=0"); }
  const log = $("#jobLog");
  if (snap.log) { log.textContent = appendTerminal(log.textContent, snap.log).slice(-60000); log.scrollTop = log.scrollHeight; }
  jobSince = snap.next;
  $("#drawer").hidden = false;
  $("#jobTitle").textContent = j.title;
  const chip = $("#jobState");
  chip.textContent = { running: "Working…", done: "Done", error: "Failed", cancelled: "Cancelled" }[j.state];
  chip.className = "chip " + (j.state === "done" ? "ok" : j.state === "running" ? "warn" : "bad");
  $("#jobCancel").hidden = j.state !== "running";
  if (j.state !== "running") {
    clearInterval(jobTimer); jobTimer = null;
    if (j.error) log.textContent += "\n" + j.error + "\n";
    if (j.id !== lastJobSeen) {
      lastJobSeen = j.id;
      if (j.state === "done") { toast(j.title + ": done"); setTimeout(() => { if (!$("#jobState").className.includes("bad")) $("#drawer").hidden = true; }, 2500); }
      else if (j.state === "error") toast(j.error.split("\n")[0], "err");
      loadApps(); refreshState();
    }
  }
}
$("#jobClose").onclick = () => ($("#drawer").hidden = true);
$("#jobCancel").onclick = () => api("job/cancel", {}).catch(fail);

// ---- header buttons -----------------------------------------------------
function preset() { try { return localStorage.getItem("preset") || "auto"; } catch (_) { return "auto"; } }
$("#preset").value = preset();
$("#preset").onchange = (e) => { try { localStorage.setItem("preset", e.target.value); } catch (_) {} };
function gpuMode() { try { return localStorage.getItem("gpu") || "auto"; } catch (_) { return "auto"; } }
$("#gpu").value = gpuMode();
$("#gpu").onchange = (e) => { try { localStorage.setItem("gpu", e.target.value); } catch (_) {} };
$("#powerBtn").onclick = async () => {
  const s = st();
  if (!installed()) return startJob("setup");
  if (s.running) {
    if (await confirmBox("Stop Android?", "Anything open in the emulator will close.", "Stop", false)) startJob("stop");
    return;
  }
  startJob("run", { preset: $("#preset").value, gpu: $("#gpu").value });
};
$("#installBtn").onclick = () => $("#file").click();
$("#file").onchange = (e) => { if (e.target.files[0]) upload(e.target.files[0]); e.target.value = ""; };
$("#quit").onclick = async () => {
  try { await api("quit", {}); } catch (_) {}
  document.body.innerHTML = '<div class="hero" style="margin-top:30vh"><h2>LeanDroid has closed</h2><p>Android keeps running if it was started. You can close this window.</p></div>';
  setTimeout(() => window.close(), 400);
};
document.querySelectorAll("#nav button").forEach((b) => (b.onclick = () => go(b.dataset.view)));
function go(v) {
  view = v;
  document.querySelectorAll("#nav button").forEach((b) => b.classList.toggle("on", b.dataset.view === v));
  $("#title").textContent = { library: "My Games", store: "Game Store", system: "System" }[v];
  render();
}

// ---- upload / drag and drop --------------------------------------------
async function upload(file) {
  if (!ready()) return toast("Start Android first, then install.", "err");
  if (!/\.(apk|xapk|apks|apkm)$/i.test(file.name)) return toast("Choose an .apk, .xapk, .apks or .apkm file.", "err");
  toast("Sending " + file.name + "…");
  const fd = new FormData(); fd.append("file", file, file.name);
  try { await api("install", fd); jobSince = 0; jobId = 0; watchJob(); } catch (e) { fail(e); }
}
let dragDepth = 0;
addEventListener("dragenter", (e) => { e.preventDefault(); dragDepth++; $("#drop").hidden = false; });
addEventListener("dragleave", () => { if (--dragDepth <= 0) { dragDepth = 0; $("#drop").hidden = true; } });
addEventListener("dragover", (e) => e.preventDefault());
addEventListener("drop", (e) => {
  e.preventDefault(); dragDepth = 0; $("#drop").hidden = true;
  if (e.dataTransfer.files[0]) upload(e.dataTransfer.files[0]);
});

// ---- actions -------------------------------------------------------------
const needAndroid = () => {
  if (ready()) return true;
  toast("Android isn't running yet.", "err", installed() ? { label: "Start", fn: () => $("#powerBtn").click() } : null);
  return false;
};
async function openStore(pkg, query) {
  if (!needAndroid()) return;
  try { await api("store", { package: pkg || "", query: query || "" }); toast("Opened in Play Store inside Android. Switch to the emulator window to continue."); }
  catch (e) { fail(e); }
}
async function playGame(pkg) { try { await api("launch", { package: pkg }); } catch (e) { fail(e); } }
async function removeGame(g) {
  if (!(await confirmBox("Uninstall " + g.name + "?", "Its data inside Android is removed too.", "Uninstall", true))) return;
  try { await api("uninstall", { package: g.package }); toast(g.name + " uninstalled"); loadApps(); } catch (e) { fail(e); }
}
async function inspectGame(g) {
  toast("Analysing " + g.name + "…");
  try {
    const r = await api("inspect", { package: g.package });
    modal((card, close) => card.append(el("h3", {}, "What " + g.name + " needs"), el("pre", {}, r.text),
      el("div", { class: "actions" }, el("button", { class: "btn primary", onclick: () => close() }, "Close"))));
  } catch (e) { fail(e); }
}

// ---- views ---------------------------------------------------------------
let lastSig = "";
function render(force) {
  const c = $("#content");
  if (!state) return;
  const s = st();
  const sig = JSON.stringify([view, installed(), s.running, s.booted, state.busy, apps && apps.map((a) => a.package), appsErr]);
  if (!force && sig === lastSig) { if (view === "system") updateSystem(); return; }
  lastSig = sig;
  c.dataset.view = view;
  if (view === "system") { c.replaceChildren(); renderSystem(c); }
  else if (view === "store") renderStore(c);
  else renderLibrary(c);
}
function gate(c) {
  if (!installed()) {
    c.replaceChildren(el("div", { class: "hero" }, el("h2", {}, "Let's set up LeanDroid"),
      el("p", {}, "One-time setup downloads Java, Google's Android emulator and an Android 14 image with the Play Store (about 2-3 GB). Nothing is installed system-wide."),
      el("button", { class: "btn primary", disabled: state && state.busy, onclick: () => startJob("setup") }, "Start setup"),
      el("button", { class: "link", onclick: () => go("system") }, "Check my PC first")));
    return true;
  }
  if (!st().running) {
    c.replaceChildren(el("div", { class: "hero" }, el("h2", {}, "Android is off"),
      el("p", {}, "Start it to play your games and use the Play Store. First start can take a couple of minutes."),
      el("button", { class: "btn primary", disabled: state && state.busy, onclick: () => $("#powerBtn").click() }, "Start Android")));
    return true;
  }
  if (!st().booted) {
    c.replaceChildren(el("div", { class: "hero" }, el("div", { class: "spin" }), el("h2", {}, "Android is starting…"), el("p", {}, "The emulator window will appear. This page updates by itself.")));
    return true;
  }
  return false;
}
let appsLoading = false;
async function loadApps() {
  if (appsLoading) return;
  appsLoading = true;
  try {
    const next = await api("apps");
    if (!apps || JSON.stringify(next) !== JSON.stringify(apps)) { apps = next; appsErr = ""; render(); }
  } catch (e) { if (apps === null) { appsErr = e.message; render(); } }
  appsLoading = false;
}
function renderLibrary(c) {
  if (gate(c)) return;
  if (apps === null) { if (!appsErr) loadApps(); c.replaceChildren(el("div", { class: "empty" }, appsErr || "Loading…")); return; }
  if (!apps.length) {
    c.replaceChildren(el("div", { class: "hero" }, el("h2", {}, "No games yet"),
      el("p", {}, "Find games in the Game Store, or drop an APK/XAPK onto this window."),
      el("div", { class: "actions" }, el("button", { class: "btn primary", onclick: () => go("store") }, "Browse the Game Store"),
        el("button", { class: "btn ghost", onclick: () => openStore() }, "Open Play Store"))));
    return;
  }
  c.replaceChildren(el("div", { class: "grid" }, apps.map((g) => el("div", { class: "tile" },
    icon(g.name, g.package), el("div", {}, el("h3", {}, g.name), el("div", { class: "sub", title: g.package }, g.package)),
    el("div", { class: "row" },
      el("button", { class: "btn primary", onclick: () => playGame(g.package) }, "Play"),
      el("button", { class: "btn ghost", title: "What this game needs", onclick: () => inspectGame(g) }, "Info"),
      el("button", { class: "btn ghost", title: "Uninstall", onclick: () => removeGame(g) }, "✕"))))));
}
function renderStore(c) {
  if (!state) return;
  const q = storeFilter.trim().toLowerCase();
  const list = catalog.filter((g) => !q || g.name.toLowerCase().includes(q) || g.genre.toLowerCase().includes(q));
  const input = el("input", { type: "search", id: "q", placeholder: "Search games, or press Enter to search all of Google Play…", value: storeFilter,
    oninput: (e) => { storeFilter = e.target.value; const pos = e.target.selectionStart; renderStore($("#content")); lastSig = ""; const n = $("#q"); n.focus(); n.setSelectionRange(pos, pos); },
    onkeydown: (e) => { if (e.key === "Enter" && storeFilter.trim()) openStore("", storeFilter); } });
  c.replaceChildren(
    el("div", { class: "bar" }, input,
      el("button", { class: "btn primary", onclick: () => (storeFilter.trim() ? openStore("", storeFilter) : openStore()) }, storeFilter.trim() ? "Search Google Play" : "Open Play Store")),
    el("div", { class: "section-t" }, "Popular games"),
    list.length ? el("div", { class: "grid" }, list.map((g) => el("div", { class: "tile" },
      icon(g.name, g.package),
      el("div", {}, el("h3", {}, g.name), el("div", { class: "sub" }, g.genre)),
      g.note ? el("span", { class: "chip warn", title: g.note }, g.note.length > 30 ? g.note.slice(0, 28) + "…" : g.note) : null,
      el("div", { class: "row" }, el("button", { class: "btn primary", onclick: () => openStore(g.package) }, "Get on Play"))))) :
      el("div", { class: "empty" }, "No match on the shelf. Press Enter to search all of Google Play."),
    el("p", { class: "sub", style: "color:var(--dim);margin-top:24px;line-height:1.5" },
      "LeanDroid doesn't host games. “Get” opens the game's page in the real Google Play Store running inside Android; sign in there once. Games with online anti-cheat may block or ban emulator accounts."));
}
let doctorData = null, doctorBusy = false;
async function runDoctor() {
  doctorBusy = true; updateSystem();
  try { doctorData = await api("doctor"); } catch (e) { fail(e); }
  doctorBusy = false; updateSystem();
}
function renderSystem(c) {
  c.append(el("div", { id: "sysChecks", class: "card" }), el("div", { id: "sysActions", class: "card" }), el("div", { id: "sysAbout", class: "card" }));
  if (!doctorData && !doctorBusy) runDoctor(); else updateSystem();
}
function updateSystem() {
  const a = $("#sysChecks"); if (!a) return;
  const mark = { ok: ["ok", "OK"], warn: ["warn", "Check"], fail: ["bad", "Fix"], info: ["", "Info"] };
  a.replaceChildren(el("div", { style: "display:flex;align-items:center;margin-bottom:6px" }, el("h3", { style: "margin:0;flex:1" }, "Health check"),
    el("button", { class: "btn small", disabled: doctorBusy, onclick: runDoctor }, doctorBusy ? "Checking…" : "Run again")),
    el("div", { class: "checks" }, (doctorData || []).map((k) => el("div", { class: "check" }, el("b", {}, k.name), el("span", {}, k.detail),
      el("span", { class: "chip " + mark[k.status][0], style: "flex:none" }, mark[k.status][1])))));
  const busy = state && state.busy;
  $("#sysActions").replaceChildren(el("h3", {}, "Maintenance"), el("div", { class: "actions" },
    el("button", { class: "btn", disabled: busy, onclick: () => startJob("setup") }, installed() ? "Repair / update install" : "Run setup"),
    el("button", { class: "btn danger", disabled: busy || !installed(), onclick: async () => {
      if (await confirmBox("Reset the virtual device?", "This deletes ALL games and data inside Android. The Play Store sign-in is removed too.", "Delete everything", true)) startJob("wipe");
    } }, "Reset device"),
    el("button", { class: "btn", onclick: saveDiagnostics, title: "Saves a zip on your Desktop with logs to send for help" }, "Save diagnostics to Desktop")));
  $("#sysAbout").replaceChildren(el("h3", {}, "About"), el("div", { class: "kv" },
    el("span", {}, "Version"), el("b", {}, state ? state.version : ""),
    el("span", {}, "Files live in"), el("b", {}, state ? state.root : ""),
    el("span", {}, "Auto profile"), el("b", {}, state ? state.auto : ""),
    el("span", {}, "Remove LeanDroid"), el("b", {}, "Delete that folder.")));
}

async function saveDiagnostics() {
  toast("Collecting diagnostics… (keep Android running if the problem just happened)");
  try {
    const r = await api("diagnostics", {});
    modal((card, close) => card.append(el("h3", {}, "Diagnostics saved"),
      el("div", { class: "empty", style: "padding:6px 0;text-align:left;word-break:break-all" }, r.path),
      el("p", { style: "color:var(--dim);line-height:1.5" }, "Send this zip when asking for help. It includes Android's system log, which can contain app names and device details."),
      el("div", { class: "actions" }, el("button", { class: "btn primary", onclick: () => close() }, "OK"))));
  } catch (e) { fail(e); }
}

// ---- boot -----------------------------------------------------------------
(async () => {
  try { catalog = await api("catalog"); } catch (e) { toast("Cannot reach LeanDroid: " + e.message, "err"); }
  await refreshState();
  const h = location.hash.slice(1);
  if (["library", "store", "system"].includes(h)) go(h);
  setInterval(refreshState, 2500);
})();
