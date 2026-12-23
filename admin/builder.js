"use strict";
const API = "/admin/plugins/forms/api/";
const texts = JSON.parse(document.getElementById("texts").textContent);
const t = text => texts[text] || text;
const get = id => document.getElementById(id);
const kinds = {
  text: "Text", textarea: "Multi-line text", email: "Email", tel: "Phone", url: "Web address", number: "Number",
  date: "Date", time: "Time", "datetime-local": "Date and time", checkbox: "Checkbox",
  select: "Selection list", radio: "Single choice", checkboxes: "Multiple choice",
};
const presets = [
  ["Any text", "", ""],
  ["Swiss postcode", "[1-9][0-9]{3}", "Enter a postcode with 4 digits."],
  ["German postcode", "[0-9]{5}", "Enter a postcode with 5 digits."],
  ["Digits only", "[0-9]+", "Use digits only."],
  ["Letters only", "[\\p{L} .'\\-]+", "Use letters only."],
];
const textual = ["text", "textarea", "email", "tel", "url"];
const settings = get("settings").elements;
const fields = get("fields");
const json = get("json");
const rows = () => Array.from(fields.children);
const custom = {};
let csrf = "", project = {checks: []}, current = {id: 0, base: ""}, dirty = false, busy = false, valid = false;

// fits tells which settings a field type has.
function fits(kind, part) {
  const own = custom[kind];
  switch (part) {
    case "options": return own ? !!own.choices : ["select", "radio", "checkboxes"].includes(kind);
    case "range": return !!own || kind === "number";
    case "length": case "pattern": return !!own || textual.includes(kind);
    case "placeholder": return !!own || textual.includes(kind) || kind === "number" || kind === "select";
    case "checks": return project.checks.length > 0 && kind !== "checkbox" && kind !== "checkboxes";
  }
  return false;
}

async function call(path, body) {
  const response = await fetch(API + path, body === undefined ? {credentials: "same-origin"} : {
    method: "POST", credentials: "same-origin",
    headers: {"Content-Type": "application/json", "X-CSRF-Token": csrf}, body: JSON.stringify(body),
  });
  const answer = await response.json().catch(() => ({}));
  if (response.ok) return answer;
  const error = new Error(typeof answer.error === "string" ? answer.error : t("The server could not finish the request."));
  error.field = answer.field || 0;
  throw error;
}

// bridge calls a service of the Studio around this frame.
function bridge(action, payload) {
  return new Promise((resolve, reject) => {
    if (window.parent === window) { reject(new Error("no studio")); return; }
    const nonce = Date.now() + "-" + Math.random().toString(36).slice(2);
    window.addEventListener("message", function reply(event) {
      const data = event.data;
      if (event.origin !== location.origin || !data || data["tonkago-bridge"] !== true || data.reply !== nonce) return;
      window.removeEventListener("message", reply);
      if (data.ok) resolve(data.payload); else reject(new Error(data.message));
    });
    window.parent.postMessage({"tonkago-bridge": true, version: 1, action, nonce, payload}, location.origin);
  });
}

function notice(text, kind = "info") {
  const box = get("notice");
  box.textContent = text;
  box.className = "plugin-notice is-" + kind;
  box.hidden = !text;
}

function read(row) {
  const el = row.elements, kind = el.kind.value;
  const out = {name: el.key.value.trim(), kind, label: el.label.value.trim(), required: el.required.checked};
  const text = name => { const value = el[name].value.trim(); if (value) out[name] = value; };
  const number = name => { if (el[name].value !== "") out[name] = Number(el[name].value); };
  text("help");
  if (fits(kind, "placeholder")) text("placeholder");
  if (fits(kind, "options")) out.options = el.options.value.split("\n").map(s => s.trim()).filter(Boolean);
  if (fits(kind, "length")) { number("min_length"); number("max_length"); }
  if (fits(kind, "range")) { number("min"); number("max"); }
  if (fits(kind, "pattern")) { text("pattern"); if (out.pattern) text("pattern_message"); }
  if (fits(kind, "checks")) {
    const checks = Array.from(row.querySelectorAll("[data-check]:checked"), input => input.value);
    if (checks.length) out.checks = checks;
  }
  return out;
}

function show() {
  const list = rows();
  list.forEach((row, i) => {
    row.querySelectorAll("[data-for]").forEach(part => { part.hidden = !fits(row.elements.kind.value, part.dataset.for); });
    row.querySelector("[data-pattern]").hidden = !row.elements.pattern.value;
    row.querySelector("[data-step='-1']").disabled = i === 0;
    row.querySelector("[data-step='1']").disabled = i === list.length - 1;
  });
  get("add").disabled = list.length >= 64;
  json.value = JSON.stringify(list.map(read), null, 2);
  refresh();
}

function buttons() {
  const open = valid && !busy && project.installed && settings.title.value.trim() !== "";
  get("save").disabled = !open;
  get("publish").disabled = !open || !settings.target.value;
  get("export").disabled = !valid;
  settings.key.readOnly = current.id > 0;
}

// refresh asks the server for the preview. It applies the same rules as for
// saving and shows own field types too.
let timer, round = 0;
function refresh() {
  valid = false;
  buttons();
  clearTimeout(timer);
  timer = setTimeout(async () => {
    const turn = ++round, list = rows();
    let html = "", problem = "", wrong = 0;
    if (list.length) {
      try {
        html = (await call("check", {fields: list.map(read), submit_label: settings.submit_label.value})).html;
      } catch (error) { problem = error.message; wrong = error.field; }
    }
    if (turn !== round) return;
    valid = html !== "";
    // The server escapes all texts of the form.
    if (valid || !list.length) get("preview").innerHTML = html;
    list.forEach((row, i) => row.classList.toggle("is-wrong", i + 1 === wrong));
    get("problem").textContent = wrong ? t("Field %d").replace("%d", wrong) + ": " + problem : problem;
    get("problem").hidden = !problem;
    buttons();
  }, 300);
}

let sampleTimer;
function trySample(row) {
  const output = row.querySelector("output"), {pattern, sample} = row.elements;
  output.textContent = "";
  clearTimeout(sampleTimer);
  if (!pattern.value || !sample.value) return;
  sampleTimer = setTimeout(async () => {
    try {
      const {match} = await call("test", {pattern: pattern.value.trim(), value: sample.value});
      output.textContent = t(match ? "Matches" : "Does not match");
      output.className = match ? "is-match" : "is-other";
    } catch (error) { output.textContent = error.message; output.className = "is-other"; }
  }, 300);
}

function change() { dirty = true; notice(""); show(); }

let dragged;
function append(f) {
  const row = get("row").content.firstElementChild.cloneNode(true);
  const el = row.elements;
  Object.entries(kinds).forEach(([value, label]) => el.kind.add(new Option(t(label), value)));
  Object.values(custom).forEach(type => el.kind.add(new Option(type.label, type.name)));
  if (![...el.kind.options].some(o => o.value === f.kind)) el.kind.add(new Option(f.kind, f.kind));
  presets.forEach(([label], i) => el.preset.add(new Option(t(label), i)));
  el.preset.add(new Option(t("Own expression"), "own"));
  const saved = f.checks || [];
  const checks = project.checks.concat(saved.filter(name => !project.checks.some(c => c.name === name)).map(name => ({name, label: name})));
  checks.forEach(check => {
    const label = document.createElement("label"), input = document.createElement("input");
    label.className = "settings-check";
    Object.assign(input, {type: "checkbox", value: check.name, checked: saved.includes(check.name)});
    input.dataset.check = "";
    label.append(input, " " + check.label);
    row.querySelector(".checks").append(label);
  });
  el.kind.value = f.kind;
  el.key.value = f.name;
  el.label.value = f.label;
  el.required.checked = !!f.required;
  el.options.value = (f.options || []).join("\n");
  for (const name of ["help", "placeholder", "min_length", "max_length", "min", "max", "pattern", "pattern_message"]) el[name].value = f[name] ?? "";
  const preset = () => { const i = presets.findIndex(p => p[1] === el.pattern.value); el.preset.value = i < 0 ? "own" : i; };
  preset();
  el.preset.onchange = () => {
    const chosen = presets[el.preset.value];
    if (!chosen) { el.pattern.focus(); return; }
    el.pattern.value = chosen[1];
    el.pattern_message.value = chosen[2] && t(chosen[2]);
    trySample(row);
    change();
  };
  el.pattern.addEventListener("input", () => { preset(); trySample(row); });
  el.sample.oninput = event => { event.stopPropagation(); trySample(row); };
  row.querySelector("[data-remove]").onclick = () => { row.remove(); change(); };
  row.querySelectorAll("[data-step]").forEach(button => button.onclick = () => {
    if (button.dataset.step === "-1") row.previousElementSibling?.before(row);
    else row.nextElementSibling?.after(row);
    change();
  });
  row.ondragstart = e => { dragged = row; e.dataTransfer.setData("text/plain", f.name); };
  row.ondragover = e => { if (dragged && dragged !== row) { e.preventDefault(); row.classList.add("target"); } };
  row.ondragleave = () => row.classList.remove("target");
  row.ondrop = e => {
    e.preventDefault();
    if (dragged && dragged !== row) {
      if (rows().indexOf(dragged) < rows().indexOf(row)) row.after(dragged);
      else row.before(dragged);
      change();
    }
    row.classList.remove("target");
  };
  row.ondragend = () => { dragged = undefined; rows().forEach(r => r.classList.remove("target")); };
  fields.append(row);
}

// fill shows a form; without one it starts empty.
function fill(form) {
  current = {id: form.id || 0, base: form.base || ""};
  for (const name of ["title", "key", "submit_label", "message"]) settings[name].value = form[name] || "";
  const target = settings.target;
  target.replaceChildren(new Option(t("Choose a destination"), ""));
  project.targets.forEach(entry => target.add(new Option(entry.label, entry.name)));
  if (form.target && !project.targets.some(entry => entry.name === form.target)) target.add(new Option(form.target, form.target));
  target.value = form.target || "";
  fields.replaceChildren();
  (Array.isArray(form.fields) ? form.fields : []).forEach(append);
  get("forms").value = current.id;
  get("state").textContent = current.id ? t(form.published ? "Published" : "Draft") : "";
  dirty = false;
  show();
}

function listForms() {
  const list = get("forms");
  list.replaceChildren(new Option(t("New form"), 0));
  project.forms.forEach(form => list.add(new Option(form.title + (form.published ? "" : " (" + t("Draft") + ")"), form.id)));
  list.value = current.id;
}

async function start() {
  project = await call("start");
  project.types.forEach(type => { custom[type.name] = type; });
  get("setup").hidden = project.installed;
  get("no-target").hidden = project.targets.length > 0;
  listForms();
}

async function store(publish) {
  busy = true;
  buttons();
  try {
    const answer = await call("save", {
      id: current.id, base: current.base, key: settings.key.value.trim(), title: settings.title.value, target: settings.target.value,
      submit_label: settings.submit_label.value, message: settings.message.value, fields: rows().map(read), publish,
    });
    current = {id: answer.id, base: answer.base};
    settings.key.value = answer.key;
    dirty = false;
    project.forms = (await call("start")).forms;
    listForms();
    get("state").textContent = t(answer.published ? "Published" : "Draft");
    notice(t(publish ? "The form is published." : "The draft is saved. Visitors see the published version."), "success");
  } catch (error) { notice(error.message, "error"); }
  busy = false;
  buttons();
}

fields.onsubmit = get("settings").onsubmit = e => e.preventDefault();
fields.oninput = change;
let ownKey = false;
get("settings").oninput = e => {
  if (e.target.id === "forms") return;
  if (e.target.name === "key") ownKey = settings.key.value !== "";
  if (e.target.name === "title" && !current.id && !ownKey) {
    settings.key.value = settings.title.value.toLowerCase().replace(/ä/g, "ae").replace(/ö/g, "oe").replace(/ü/g, "ue").replace(/ß/g, "ss")
      .normalize("NFD").replace(/[\u0300-\u036f]/g, "").replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "").slice(0, 64);
  }
  dirty = true;
  notice("");
  if (e.target.name === "submit_label") refresh(); else buttons();
};
get("forms").onchange = async e => {
  const id = Number(e.target.value);
  try {
    if (dirty && !await bridge("confirm", {title: t("Form builder"), message: t("Discard the unsaved changes?"), confirm_label: t("Discard")})) {
      e.target.value = current.id;
      return;
    }
    notice("");
    ownKey = false;
    fill(id ? await call("form?id=" + id) : {});
  } catch (error) { e.target.value = current.id; notice(error.message, "error"); }
};
get("add").onclick = () => {
  let i = 1;
  while (rows().some(row => row.elements.key.value === "field" + i)) i++;
  append({kind: "text", name: "field" + i, label: ""});
  change();
  fields.lastElementChild.elements.label.focus();
};
get("save").onclick = () => store(false);
get("publish").onclick = () => store(true);
get("install").onclick = async () => {
  try { await call("setup", {}); await start(); notice(t("Forms can now be saved."), "success"); buttons(); }
  catch (error) { notice(error.message, "error"); }
};
get("load").onclick = () => {
  try {
    const data = JSON.parse(json.value);
    if (!Array.isArray(data) || data.length > 64 || data.some(f => !f || typeof f !== "object")) throw new Error();
    fields.replaceChildren();
    data.forEach(f => append({...f, name: String(f.name ?? ""), kind: String(f.kind ?? "text"), label: String(f.label ?? ""),
      options: Array.isArray(f.options) ? f.options.map(String) : [], checks: Array.isArray(f.checks) ? f.checks.map(String) : []}));
    change();
  } catch { get("problem").textContent = t("The definition is not a valid field list."); get("problem").hidden = false; }
};
get("export").onclick = () => {
  const link = document.createElement("a");
  link.download = (settings.key.value || "form") + ".json";
  link.href = URL.createObjectURL(new Blob([JSON.stringify(rows().map(read), null, 2)], {type: "application/json"}));
  link.click();
  setTimeout(() => URL.revokeObjectURL(link.href), 1000);
};

(async () => {
  try {
    const me = await fetch("/admin/api/v1/auth/me", {credentials: "same-origin"});
    csrf = (await me.json()).csrf_token || "";
    await start();
    fill({});
  } catch (error) { notice(error.message, "error"); }
})();
