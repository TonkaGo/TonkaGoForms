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
const icons = {
  text: "short_text", textarea: "notes", email: "mail", tel: "call", url: "link", number: "pin", date: "calendar_today",
  time: "schedule", "datetime-local": "event", checkbox: "check_box", select: "list", radio: "radio_button_checked", checkboxes: "checklist",
};
const widths = {3: "1/4", 4: "1/3", 6: "1/2", 8: "2/3", 9: "3/4"};
const presets = [
  ["Any text", "", ""],
  ["Swiss postcode", "[1-9][0-9]{3}", "Enter a postcode with 4 digits."],
  ["German postcode", "[0-9]{5}", "Enter a postcode with 5 digits."],
  ["Email address", "[^\\s@]+@[^\\s@]+\\.[^\\s@]{2,}", "Enter a valid email address."],
  ["Phone number", "\\+?[0-9 \\(\\)\\/.\\-]{5,30}", "Enter a valid phone number."],
  ["Web address with https", "https?:\\/\\/[^\\s\\/]+\\.[^\\s]+", "Enter an address that starts with https://."],
  ["IBAN", "[A-Z]{2}[0-9]{2}( ?[A-Z0-9]){11,30}", "Enter a valid IBAN."],
  ["Swiss social security number", "756\\.?[0-9]{4}\\.?[0-9]{4}\\.?[0-9]{2}", "Enter a number such as 756.1234.5678.97."],
  ["Digits only", "[0-9]+", "Use digits only."],
  ["Letters and digits", "[\\p{L}0-9]+", "Use letters and digits only."],
  ["Letters only", "[\\p{L} .'\\-]+", "Use letters only."],
];
const textual = ["text", "textarea", "email", "tel", "url"];
const settings = get("settings").elements;
const fields = get("fields");
const json = get("json");
const rows = () => Array.from(fields.children);
const custom = {};
let ownKey = false;
let csrf = "", project = {checks: [], targets: [], forms: [], languages: [], classes: [], fits: {}}, current = {id: 0, base: ""}, stored = {}, dirty = false, busy = false, valid = false;

// Texts exist per language, "" is the default language of the website. The same
// inputs show the chosen one, everything else applies to all languages.
const fieldTexts = ["label", "help", "placeholder", "pattern_message"];
const formTexts = ["submit_label", "message", "redirect", "mail", "confirm"];
let lang = "", after = {"": {}};
function keep(elements, names, texts) {
  texts[lang] ||= {};
  for (const name of names) texts[lang][name] = elements[name].value.trim();
}
function display(elements, names, texts) {
  for (const name of names) {
    elements[name].value = texts[lang]?.[name] || "";
    elements[name].dataset.hint ??= elements[name].placeholder;
    elements[name].placeholder = lang && texts[""][name] || elements[name].dataset.hint;
    if (elements[name].dataset.studioReference) elements[name].dispatchEvent(new Event("change"));
  }
}
// Each option keeps its texts by language. Without an own key its text is the
// key, so the key of a new option follows while somebody types.
const optionNodes = row => Array.from(row.querySelector("[data-options]").children);
const optionKey = node => node.querySelector("[data-option-key]");
const optionText = node => node.querySelector("[data-option-text]");
const valueOf = node => optionKey(node).value.trim() || node.texts[""] || Object.values(node.texts).find(Boolean) || "";
const filledOptions = row => optionNodes(row).filter(valueOf);
function optionsOf(row) {
  return filledOptions(row).map(node => {
    const value = valueOf(node), label = node.texts[""] || value;
    return label === value ? value : {value, label};
  });
}
function addOption(row, texts = {}, key = "", after) {
  const node = get("option").content.firstElementChild.cloneNode(true), text = optionText(node);
  node.texts = texts;
  optionKey(node).value = key;
  text.value = texts[lang] || "";
  node.querySelector("[data-drop]").onclick = () => { node.remove(); change(); };
  node.querySelectorAll("[data-move]").forEach(button => button.onclick = () => {
    if (button.dataset.move === "-1") node.previousElementSibling?.before(node);
    else node.nextElementSibling?.after(node);
    change();
  });
  node.addEventListener("keydown", e => {
    if (e.key !== "Enter" || e.isComposing || e.target.tagName !== "INPUT") return;
    e.preventDefault();
    optionText(addOption(row, {}, "", node)).focus();
    change();
  });
  // A pasted list becomes one option per line.
  text.addEventListener("paste", e => {
    const lines = e.clipboardData.getData("text").split(/\r?\n/).map(s => s.trim()).filter(Boolean);
    if (lines.length < 2) return;
    e.preventDefault();
    text.setRangeText(lines[0], text.selectionStart, text.selectionEnd, "end");
    lines.slice(1).reduce((last, line) => addOption(row, {[lang]: line}, "", last), node);
    change();
  });
  if (after) after.after(node); else row.querySelector("[data-options]").append(node);
  return node;
}
function displayOptions(row) {
  optionNodes(row).forEach(node => { optionText(node).value = node.texts[lang] || ""; });
}
// hintOptions shows what applies to an empty key or text.
function hintOptions(row) {
  const nodes = optionNodes(row);
  nodes.forEach((node, i) => {
    const value = valueOf(node);
    optionKey(node).placeholder = value;
    optionText(node).placeholder = lang && node.texts[""] || value;
    node.querySelector("[data-move='-1']").disabled = i === 0;
    node.querySelector("[data-move='1']").disabled = i === nodes.length - 1;
  });
  row.querySelector("[data-add-option]").disabled = nodes.length >= 100;
}
function keepRow(row) {
  keep(row.elements, fieldTexts, row.texts);
  optionNodes(row).forEach(node => { node.texts[lang] = optionText(node).value.trim(); });
}
function speak(language) {
  rows().forEach(keepRow);
  keep(settings, formTexts, after);
  lang = language;
  displayTexts();
  show();
}
function displayTexts() {
  showLanguage();
  rows().forEach(row => { display(row.elements, fieldTexts, row.texts); displayOptions(row); });
  display(settings, formTexts, after);
  displayCode(document);
}
const multilingual = () => settings.multilingual.checked && project.languages.length > 1;
const defaultCode = () => project.languages.find(l => l.default)?.code || "";
// displayCode names the language next to each text, as in the object editor.
function displayCode(root) {
  const code = multilingual() ? " (" + (lang || defaultCode()).toUpperCase() + ")" : "";
  root.querySelectorAll("[data-code]").forEach(mark => { mark.textContent = code; });
}
// showLanguage tells the picker of the Studio about a change from here.
function showLanguage() {
  get("language").value = lang || defaultCode();
  get("language").dispatchEvent(new Event("change"));
}
// translations leaves out empty texts, the server falls back for them.
function translations(texts) {
  const out = {};
  for (const [language, entry] of Object.entries(texts)) {
    const filled = Object.entries(entry).filter(([, value]) => value && (typeof value !== "object" || Object.keys(value).length));
    if (language && filled.length) out[language] = Object.fromEntries(filled);
  }
  return out;
}

// afterwards is what differs per language after sending, as the server reads it.
function afterwards() {
  keep(settings, formTexts, after);
  return translations(Object.fromEntries(Object.entries(after).map(([language, texts]) => [language, {...texts, mail: Number(texts.mail) || 0, confirm: settings.confirmation.checked && Number(texts.confirm) || 0}])));
}

// offerEmailFields fills the lists of e-mail fields. A choice belongs to its
// field and stays when somebody changes the key.
function offerEmailFields(list) {
  const found = list.filter(row => row.elements.kind.value === "email"), nameOf = row => row.elements.key.value.trim();
  for (const select of [settings.reply_field, settings.confirm_field]) {
    const reply = select === settings.reply_field;
    const wanted = select.dataset.chosen || "";
    let row = found.includes(select.row) ? select.row : found.find(row => wanted && nameOf(row) === wanted);
    if (!row && !reply) row = found[0];
    const offered = found.map(row => [nameOf(row), row.elements.label.value.trim() || row.texts[""].label || nameOf(row)]);
    const signature = JSON.stringify(offered);
    if (select.dataset.offered !== signature) {
      select.replaceChildren(...(reply ? [new Option(t("First e-mail field"), "")] : []), ...offered.map(([name, label]) => new Option(label === name ? name : label + " (" + name + ")", name)));
      select.dataset.offered = signature;
    }
    select.row = row;
    select.value = select.dataset.chosen = row ? nameOf(row) : "";
  }
  get("reply-row").hidden = found.length < 2;
  get("confirm-hint").hidden = found.length > 0;
}
function chooseEmailField(select) {
  select.dataset.chosen = select.value;
  select.row = rows().find(row => select.value && row.elements.key.value.trim() === select.value);
}

// fits tells which settings a field type has.
function fits(kind, part) {
  const own = custom[kind];
  switch (part) {
    case "options": return own ? !!own.choices : ["select", "radio", "checkboxes"].includes(kind);
    case "range": return !!own || kind === "number";
    case "length": case "pattern": return !!own || textual.includes(kind);
    case "placeholder": return !!own || textual.includes(kind) || kind === "number" || kind === "select";
    case "object": return entryClass() !== "" && !!project.fits[kind];
    case "checks": return project.checks.length > 0 && kind !== "checkbox" && kind !== "checkboxes";
  }
  return false;
}

// A form can save submissions in a class of the project. Each field then names
// the object field, row.dataset.object, and only suitable ones are offered.
const entryClass = () => settings.entries.checked ? settings.entry_class.value : "";
const objectFieldsFor = row => (project.classes.find(c => c.key === entryClass())?.fields || []).filter(f => (project.fits[row.elements.kind.value] || []).includes(f.type));
function offerObjectFields(list) {
  const known = project.classes.some(c => c.key === entryClass());
  if (known) list.forEach(row => { if (!objectFieldsFor(row).some(f => f.name === row.dataset.object)) row.dataset.object = ""; });
  const taken = list.map(row => row.dataset.object);
  for (const row of list) {
    const own = row.dataset.object, select = row.elements.object_field;
    // Without the right on the class the saved choice stays as it is.
    const offered = known ? objectFieldsFor(row).filter(f => f.name === own || !taken.includes(f.name)) : own ? [{name: own, title: own}] : [];
    const signature = JSON.stringify(offered);
    if (select.dataset.offered !== signature) {
      select.replaceChildren(new Option(t("Do not save"), ""), ...offered.map(f => new Option(f.title === f.name ? f.name : f.title + " (" + f.name + ")", f.name)));
      select.dataset.offered = signature;
    }
    select.value = own;
    requireField(row, offered.some(f => f.name === own && f.required));
  }
  const lost = entryClass() ? taken.filter(name => !name).length : 0;
  get("class-settings").hidden = get("folder-settings").hidden = !settings.entries.checked;
  settings.entry_folder.placeholder = "/form-entries/" + (settings.key.value.trim() || "…");
  refreshStudioFields();
  get("class-hint").hidden = !lost;
  get("class-hint").textContent = t("Form fields that are not saved: %d").replace("%d", lost);
  get("class-new").hidden = !project.manage_classes;
  get("class-extend").hidden = !project.manage_classes || !known || !lost && !list.some(lacksOptions);
}
// lacksOptions tells that the object field does not accept every option yet.
function lacksOptions(row) {
  const target = objectFieldsFor(row).find(f => f.name === row.dataset.object);
  return !!target?.options && target.type !== "gender" && fits(row.elements.kind.value, "options") && filledOptions(row).some(node => !target.options.includes(valueOf(node)));
}
// requireField fixes the switch while the object field is required. Afterwards
// the own choice applies again.
function requireField(row, must) {
  const input = row.elements.required;
  if (must && !input.disabled) row.dataset.required = input.checked ? "1" : "";
  if (must) input.checked = true;
  else if (input.disabled) input.checked = row.dataset.required === "1";
  input.disabled = must;
  row.querySelector("[data-must]").hidden = !must;
}
// Fields whose key is the name of an object field are matched at once.
function matchObjectFields() {
  const list = rows();
  for (const row of list) {
    const name = row.elements.key.value.trim();
    if (!row.dataset.object && objectFieldsFor(row).some(f => f.name === name) && !list.some(other => other.dataset.object === name)) row.dataset.object = name;
  }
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
  keepRow(row);
  const el = row.elements, kind = el.kind.value, base = row.texts[""];
  const out = {name: el.key.value.trim(), kind, label: base.label, required: el.required.checked};
  const text = name => { const value = name in base ? base[name] : el[name].value.trim(); if (value) out[name] = value; };
  const number = name => { if (el[name].value !== "") out[name] = Number(el[name].value); };
  if (row.dataset.width !== "12") out.width = Number(row.dataset.width);
  if (fits(kind, "object") && row.dataset.object) out.object_field = row.dataset.object;
  text("help");
  if (fits(kind, "placeholder")) text("placeholder");
  if (fits(kind, "options")) out.options = optionsOf(row);
  if (fits(kind, "length")) { number("min_length"); number("max_length"); }
  if (fits(kind, "range")) { number("min"); number("max"); }
  if (fits(kind, "pattern")) { text("pattern"); if (out.pattern) text("pattern_message"); }
  if (fits(kind, "checks")) {
    const checks = Array.from(row.querySelectorAll("[data-check]:checked"), input => input.value);
    if (checks.length) out.checks = checks;
  }
  const others = {};
  for (const [language, entry] of Object.entries(row.texts)) {
    others[language] = {
      label: entry.label, help: entry.help, placeholder: out.placeholder !== undefined || fits(kind, "placeholder") ? entry.placeholder : "",
      pattern_message: out.pattern ? entry.pattern_message : "",
      options: Object.fromEntries((out.options ? filledOptions(row) : []).filter(node => node.texts[language]).map(node => [valueOf(node), node.texts[language]])),
    };
  }
  const translated = translations(others);
  if (Object.keys(translated).length) out.translations = translated;
  return out;
}

// definition is a plain field list, or an object when the form has a setting.
function definition() {
  const list = rows().map(read), stack = settings.stack.value;
  return stack === "medium" ? list : {stack, fields: list};
}

function show() {
  const list = rows();
  offerEmailFields(list);
  offerObjectFields(list);
  get("language-row").hidden = !multilingual();
  list.forEach((row, i) => {
    const el = row.elements, width = Number(row.dataset.width);
    row.querySelectorAll("[data-for]").forEach(part => { part.hidden = !fits(el.kind.value, part.dataset.for); });
    row.querySelector("[data-pattern]").hidden = !el.pattern.value;
    row.querySelector("[data-step='-1']").disabled = i === 0;
    row.querySelector("[data-step='1']").disabled = i === list.length - 1;
    row.querySelector(".item-label").textContent = el.label.value.trim() || row.texts[""].label || t("New field");
    row.querySelector("small").textContent = (el.required.checked ? "* " : "") + (widths[width] || "");
    row.querySelector("[data-icon]").textContent = icons[el.kind.value] || "extension";
    row.querySelectorAll("[data-width]").forEach(button => {
      const active = Number(button.dataset.width) === width;
      button.classList.toggle("is-active", active);
      button.setAttribute("aria-pressed", active);
    });
  });
  get("add").disabled = list.length >= 64;
  get("field-count").textContent = list.length || "";
  json.value = JSON.stringify(definition(), null, 2);
  list.forEach(hintOptions);
  refresh();
}

// open shows the settings of one entry of the structure and marks its field.
function open(item) {
  document.querySelectorAll(".item").forEach(other => {
    const active = other === item;
    other.classList.toggle("is-open", active);
    other.querySelector(".item-body").hidden = !active;
    other.querySelector(".item-open").setAttribute("aria-expanded", active);
  });
  mark();
}
const shown = () => Array.from(get("preview").querySelectorAll("form > .tonkago-form-field"));
function mark() {
  const list = rows();
  shown().forEach((field, i) => field.classList.toggle("is-chosen", !!list[i]?.classList.contains("is-open")));
}

const delivers = () => settings.entries.checked || Number((lang ? after[""] : {mail: settings.mail.value}).mail) > 0 || settings.target.value !== "";
function buttons() {
  const ready = valid && !busy && project.can_save && settings.title.value.trim() !== "";
  get("save").disabled = !ready;
  get("publish").disabled = !ready || !delivers();
  get("publish").title = ready && !delivers() ? t("Choose what happens with a submission.") : "";
  get("discard").disabled = busy || !dirty;
  get("class-new").disabled = get("class-extend").disabled = !valid || busy;
  get("export").disabled = !valid;
  settings.key.readOnly = current.id > 0;
  get("name").textContent = settings.title.value.trim() || t("New form");
  get("unsaved").hidden = !dirty;
  get("mail-settings").hidden = !settings.mail.value && !Object.entries(after).some(([language, texts]) => language !== lang && texts.mail);
  get("confirm-settings").hidden = !settings.confirmation.checked;
  get("captcha-open").hidden = !settings.captcha.checked || !project.captcha?.editable;
  get("captcha-missing").hidden = !settings.captcha.checked || !project.captcha || !!project.captcha.provider;
  const provider = settings.captcha.checked && project.captcha?.provider;
  get("captcha-note").hidden = !provider;
  get("captcha-note").textContent = provider === "recaptcha-v3" ? t("reCAPTCHA v3 is invisible. The website only shows its badge at the bottom right.") : t("The CAPTCHA appears on the website, not in this preview.");
  get("steps").textContent = delivers() ? "" : t("not set");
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
    const others = afterwards();
    if (list.length) {
      try {
        html = (await call("check", {fields: definition(), submit_label: after[""].submit_label, translations: others, language: lang})).html;
      } catch (error) { problem = error.message; wrong = error.field; }
    }
    if (turn !== round) return;
    valid = html !== "";
    // The server escapes all texts of the form.
    if (valid || !list.length) get("preview").innerHTML = html;
    get("empty").hidden = list.length > 0;
    get("sheet").classList.toggle("is-stale", !valid && list.length > 0);
    list.forEach((row, i) => row.classList.toggle("is-wrong", i + 1 === wrong));
    mark();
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
  row.texts = {"": Object.fromEntries(fieldTexts.map(name => [name, f[name] || ""]))};
  for (const [language, texts] of Object.entries(f.translations || {})) row.texts[language] = {...texts};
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
  row.dataset.object = f.object_field || "";
  el.object_field.addEventListener("input", () => { row.dataset.object = el.object_field.value; });
  row.dataset.width = f.width || 12;
  row.querySelectorAll("[data-width]").forEach(button => button.onclick = () => { row.dataset.width = button.dataset.width; change(); });
  row.querySelector(".item-open").onclick = () => open(row.classList.contains("is-open") ? null : row);
  el.kind.value = f.kind;
  el.key.value = f.name;
  el.required.checked = !!f.required;
  for (const option of f.options?.length ? f.options : [""]) {
    const {value, label} = option?.constructor === Object ? option : {value: option};
    const key = String(value ?? ""), texts = {"": String(label || key)};
    for (const [language, entry] of Object.entries(f.translations || {})) texts[language] = entry.options?.[key] || "";
    addOption(row, texts, key);
  }
  row.querySelector("[data-add-option]").onclick = () => { optionText(addOption(row)).focus(); change(); };
  for (const name of ["min_length", "max_length", "min", "max", "pattern"]) el[name].value = f[name] ?? "";
  display(el, fieldTexts, row.texts);
  displayCode(row);
  const preset = () => { const i = presets.findIndex(p => p[1] === el.pattern.value); el.preset.value = i < 0 ? "own" : i; };
  preset();
  el.preset.onchange = () => {
    const chosen = presets[el.preset.value];
    if (!chosen) { el.pattern.focus(); return; }
    el.pattern.value = chosen[1];
    row.texts[""].pattern_message = chosen[2] && t(chosen[2]);
    display(el, ["pattern_message"], row.texts);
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
  row.ondragover = e => {
    if (!dragged || dragged === row) return;
    e.preventDefault();
    const box = row.getBoundingClientRect(), after = e.clientY > box.top + box.height / 2;
    row.classList.toggle("is-after", after);
    row.classList.toggle("is-before", !after);
  };
  row.ondragleave = () => row.classList.remove("is-before", "is-after");
  row.ondrop = e => {
    e.preventDefault();
    if (dragged && dragged !== row) {
      if (row.classList.contains("is-after")) row.after(dragged); else row.before(dragged);
      change();
    }
    row.classList.remove("is-before", "is-after");
  };
  row.ondragend = () => { dragged = undefined; rows().forEach(r => r.classList.remove("is-before", "is-after")); };
  fields.append(row);
  return row;
}

function badge(published) {
  const state = get("state");
  state.hidden = !current.id;
  state.textContent = t(published ? "Published" : "Draft");
  state.classList.toggle("is-success", !!published);
}

// The fields of the Studio learn of a value set from here by a change event.
function refreshStudioFields() {
  for (const field of settings) if (field.matches("[data-studio-reference], [data-studio-filter]")) field.dispatchEvent(new Event("change"));
}

function offerClasses(chosen) {
  const classes = settings.entry_class;
  classes.replaceChildren(new Option(t("Standard: all answers as text"), ""), ...project.classes.map(c => new Option(c.name, c.key)));
  if (chosen && !project.classes.some(c => c.key === chosen)) classes.add(new Option(chosen, chosen));
  classes.value = chosen;
}

// fill shows a form, without one it starts empty.
function fill(form) {
  stored = form;
  current = {id: form.id || 0, base: form.base || ""};
  const saved = Array.isArray(form.fields) ? {fields: form.fields} : form.fields || {};
  for (const name of ["title", "key", "mail_to", "entry_folder"]) settings[name].value = form[name] || "";
  for (const name of ["entries", "captcha"]) settings[name].checked = !!form[name];
  settings.confirmation.checked = !!form.confirm_field;
  for (const name of ["reply_field", "confirm_field"]) { settings[name].row = null; settings[name].dataset.chosen = form[name] || ""; }
  settings.stack.value = saved.stack || "medium";
  settings.multilingual.checked = !form.single_language;
  offerClasses(form.entry_class || "");
  after = {"": {submit_label: form.submit_label || "", message: form.message || "", redirect: form.redirect || "", mail: String(form.mail || ""), confirm: String(form.confirm || "")}};
  for (const [language, texts] of Object.entries(form.translations || {})) after[language] = {...texts, mail: String(texts.mail || ""), confirm: String(texts.confirm || "")};
  // A new form starts with the texts that all languages fall back to.
  if (!current.id || !multilingual()) lang = "";
  const target = settings.target;
  target.replaceChildren(new Option(t("None"), ""));
  project.targets.forEach(entry => target.add(new Option(entry.label, entry.name)));
  if (form.target && !project.targets.some(entry => entry.name === form.target)) target.add(new Option(form.target, form.target));
  target.value = form.target || "";
  get("target-row").hidden = target.options.length < 2;
  fields.replaceChildren();
  (Array.isArray(saved.fields) ? saved.fields : []).forEach(append);
  displayTexts();
  dirty = ownKey = false;
  badge(form.published);
  listForms();
  show();
  open(current.id ? null : get("general"));
}

function symbol(name) {
  const icon = document.createElement("span");
  icon.className = "material-symbol";
  icon.setAttribute("aria-hidden", "true");
  icon.textContent = name;
  return icon;
}

function listForms() {
  const words = get("search").value.trim().toLowerCase();
  get("forms").replaceChildren(...project.forms.filter(form => form.title.toLowerCase().includes(words)).map(form => {
    const entry = document.createElement("div"), button = document.createElement("button"), remove = document.createElement("button");
    const label = document.createElement("span"), active = form.id === current.id;
    entry.className = "form-entry";
    button.type = remove.type = "button";
    button.className = "settings-workspace-item" + (active ? " active" : "");
    if (active) button.setAttribute("aria-current", "page");
    label.className = "settings-workspace-item-label";
    label.textContent = form.title;
    button.append(symbol("dynamic_form"), label);
    if (!form.published) {
      const meta = document.createElement("span");
      meta.className = "settings-workspace-item-meta studio-pill";
      meta.textContent = t("Draft");
      button.append(meta);
    }
    button.onclick = () => go(form.id);
    remove.className = "item-tool form-delete";
    remove.title = t("Delete");
    remove.setAttribute("aria-label", t("Delete") + ": " + form.title);
    remove.append(symbol("delete"));
    remove.onclick = () => drop(form);
    entry.append(button, remove);
    return entry;
  }));
}

async function start() {
  project = await call("start");
  project.types.forEach(type => { custom[type.name] = type; });
  get("setup").hidden = project.can_save;
  get("language").replaceChildren(...project.languages.map(l => new Option(l.name, l.code)));
  if (!project.languages.some(l => l.code === lang)) lang = "";
  showLanguage();
  get("multilingual-row").hidden = project.languages.length < 2;
}

const mayLeave = async () => !dirty || await bridge("confirm", {title: t("Form builder"), message: t("Discard the unsaved changes?"), confirm_label: t("Discard")});

// go opens another form, 0 is a new one.
async function go(id, force) {
  try {
    if (busy || !force && !await mayLeave()) return;
    notice("");
    fill(id ? await call("form?id=" + id) : {});
  } catch (error) { notice(error.message, "error"); }
}

// drop deletes through the Studio API: rights, trash and the check for pages
// that use the form are the same as for every object.
async function drop(form) {
  try {
    const sure = await bridge("confirm", {title: t("Delete form"), message: t("Move the form “%s” to the trash?").replace("%s", form.title), confirm_label: t("Delete"), danger: true});
    if (!sure) return;
    const response = await fetch("/admin/api/v1/objects/" + form.id, {method: "DELETE", credentials: "same-origin", headers: {"X-CSRF-Token": csrf}});
    if (response.status === 409) throw new Error(t("The form is still used, for example on a page. Remove it there first."));
    if (!response.ok) throw new Error(t(response.status === 403 ? "You do not have the rights for this." : "The server could not finish the request."));
    await start();
    if (form.id === current.id) fill({}); else listForms();
    notice(t("The form is in the trash."), "success");
    bridge("refresh").catch(() => {});
  } catch (error) { notice(error.message, "error"); }
}

async function store(publish) {
  busy = true;
  buttons();
  try {
    const others = afterwards(), {submit_label, message, redirect, mail, confirm} = after[""], confirmed = settings.confirmation.checked;
    const form = {
      key: settings.key.value.trim(), title: settings.title.value, submit_label, fields: definition(), translations: others,
      target: settings.target.value, entries: settings.entries.checked, entry_class: settings.entry_class.value, entry_folder: settings.entry_folder.value.trim(), single_language: !settings.multilingual.checked, mail: Number(mail) || 0, mail_to: settings.mail_to.value,
      reply_field: settings.reply_field.value, confirm_field: confirmed ? settings.confirm_field.value : "", confirm: confirmed && Number(confirm) || 0,
      message, redirect, captcha: settings.captcha.checked,
    };
    const answer = await call("save", {...form, id: current.id, base: current.base, publish});
    current = {id: answer.id, base: answer.base};
    stored = {...form, ...answer};
    // Saved answers refer to the key, it stays when the text changes.
    rows().forEach(row => filledOptions(row).forEach(node => { optionKey(node).value = valueOf(node); }));
    settings.key.value = answer.key;
    dirty = false;
    badge(answer.published);
    await start();
    listForms();
    notice(t(publish ? "The form is published." : "The draft is saved. Visitors see the published version."), "success");
  } catch (error) { notice((error.field ? t("Field %d").replace("%d", error.field) + ": " : "") + error.message, "error"); }
  busy = false;
  buttons();
}

fields.onsubmit = get("settings").onsubmit = e => e.preventDefault();
fields.oninput = change;
get("settings").oninput = e => {
  if (e.target.name === "key") ownKey = settings.key.value !== "";
  if (e.target.name === "title" && !current.id && !ownKey) {
    settings.key.value = settings.title.value.toLowerCase().replace(/ä/g, "ae").replace(/ö/g, "oe").replace(/ü/g, "ue").replace(/ß/g, "ss")
      .normalize("NFD").replace(/[\u0300-\u036f]/g, "").replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "").slice(0, 64);
  }
  touched();
  if (e.target.name === "reply_field" || e.target.name === "confirm_field") chooseEmailField(e.target);
  if (e.target.name === "entries" || e.target.name === "entry_class") matchObjectFields();
  if (e.target.name === "multilingual") speak("");
  else if (["stack", "entries", "entry_class"].includes(e.target.name)) show(); else if (e.target.name === "submit_label") refresh(); else buttons();
};
function touched() { dirty = true; notice(""); }
document.querySelectorAll("#settings .item").forEach(item => {
  item.querySelector(".item-open").onclick = () => open(item.classList.contains("is-open") ? null : item);
});
get("search").oninput = listForms;
get("new").onclick = async () => { await go(0); settings.title.focus(); };
get("reload").onclick = async () => { if (await mayLeave()) { await start(); await go(current.id, true); } };
get("discard").onclick = () => { notice(""); fill(stored); };
get("language").onchange = () => {
  const chosen = get("language").value, next = chosen === defaultCode() ? "" : chosen;
  if (next !== lang) speak(next);
};
get("add").onclick = () => {
  if (lang) speak(""); // the default language needs the label
  let i = 1;
  while (rows().some(row => row.elements.key.value === "field" + i)) i++;
  const row = append({kind: "text", name: "field" + i, label: ""});
  change();
  open(row);
  row.elements.label.focus();
};
get("preview").onclick = e => {
  const row = rows()[shown().indexOf(e.target.closest(".tonkago-form-field"))];
  e.preventDefault();
  if (!row) return;
  open(row);
  row.scrollIntoView({block: "nearest"});
  row.elements.label.focus({preventScroll: true});
};
get("devices").onclick = e => {
  const chosen = e.target.closest("[data-device]");
  if (!chosen) return;
  get("sheet").dataset.device = chosen.dataset.device;
  get("devices").querySelectorAll("button").forEach(button => {
    button.classList.toggle("is-active", button === chosen);
    button.setAttribute("aria-pressed", button === chosen);
  });
};
new ResizeObserver(() => {
  const form = get("preview").firstElementChild && get("preview").querySelector("form");
  get("size").textContent = form ? Math.round(form.getBoundingClientRect().width) + " px" : "";
}).observe(get("preview"));
document.addEventListener("keydown", e => {
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "s") {
    e.preventDefault();
    if (!get("save").disabled) store(false);
  }
});

const captcha = get("captcha").querySelector("form").elements;
function captchaFields() {
  const provider = captcha.provider.value, saved = project.captcha;
  get("score").hidden = provider !== "recaptcha-v3";
  get("secret-hint").textContent = saved.secret_set && provider === saved.provider ? t("A secret key is stored. Leave this empty to keep it.") : "";
}
get("captcha-open").onclick = () => {
  const saved = project.captcha;
  captcha.provider.value = saved.provider || "turnstile";
  captcha.site_key.value = saved.site_key;
  captcha.secret.value = "";
  captcha.min_score.value = saved.min_score || 0.5;
  get("captcha-fixed").hidden = !saved.fixed;
  for (const name of ["provider", "site_key", "secret", "min_score"]) captcha[name].disabled = saved.fixed;
  get("captcha-save").hidden = saved.fixed;
  get("captcha-problem").hidden = true;
  captchaFields();
  get("captcha").showModal();
};
captcha.provider.onchange = () => { captcha.secret.value = ""; captchaFields(); };
get("captcha-close").onclick = () => get("captcha").close();
get("captcha").querySelector("form").onsubmit = async e => {
  e.preventDefault();
  get("captcha-save").disabled = true;
  try {
    project.captcha = await call("captcha", {
      provider: captcha.provider.value, site_key: captcha.site_key.value.trim(), secret: captcha.secret.value.trim(),
      min_score: captcha.provider.value === "recaptcha-v3" ? Number(captcha.min_score.value) : 0,
    });
    get("captcha").close();
    notice(t("The CAPTCHA settings are saved."), "success");
    buttons();
  } catch (error) { get("captcha-problem").textContent = error.message; get("captcha-problem").hidden = false; }
  captcha.secret.value = "";
  get("captcha-save").disabled = false;
};
// The class dialog lists the form fields that would get an object field. The
// server finds the names and types and never changes an existing field.
const plain = text => text.replace(/ä/g, "ae").replace(/ö/g, "oe").replace(/ü/g, "ue").replace(/Ä/g, "Ae").replace(/Ö/g, "Oe").replace(/Ü/g, "Ue").replace(/ß/g, "ss").normalize("NFD").replace(/[\u0300-\u036f]/g, "");
let extending = false;
function askClass(extend) {
  const form = get("class-dialog").querySelector("form").elements, list = rows().filter(row => !extend || !row.dataset.object);
  extending = extend;
  get("class-title").textContent = t(extend ? "Add missing fields to the class" : "Create class from this form");
  get("class-info").textContent = t(extend ? "Existing fields and saved objects stay as they are. Missing options are added too." : "The class gets one field for each chosen form field, with the matching type.");
  get("class-save").textContent = t(extend ? "Add" : "Create");
  get("class-name").hidden = extend;
  form.name.required = !extend;
  form.name.value = extend ? "" : plain(settings.title.value).split(/[^a-zA-Z0-9]+/).filter(Boolean).map(word => word[0].toUpperCase() + word.slice(1)).join("").replace(/^[0-9]+/, "").slice(0, 64);
  get("class-fields").replaceChildren(...list.map(row => {
    const label = document.createElement("label"), input = document.createElement("input"), kind = document.createElement("small"), key = row.elements.key.value.trim();
    label.className = "settings-check";
    Object.assign(input, {type: "checkbox", value: key, checked: true});
    kind.className = "hint";
    kind.textContent = row.elements.kind.selectedOptions[0].textContent;
    label.append(input, " " + (row.texts[""].label || key) + " ", kind);
    return label;
  }));
  get("class-problem").hidden = true;
  get("class-dialog").showModal();
}
get("class-new").onclick = () => askClass(false);
get("class-extend").onclick = () => askClass(true);
get("class-close").onclick = () => get("class-dialog").close();
get("class-dialog").querySelector("form").onsubmit = async e => {
  e.preventDefault();
  const save = Array.from(get("class-fields").querySelectorAll("input:checked"), input => input.value);
  get("class-save").disabled = true;
  try {
    const list = definition();
    // A new class replaces the choices for another one.
    if (!extending) (Array.isArray(list) ? list : list.fields).forEach(f => { delete f.object_field; });
    const answer = await call("class", {class: extending ? entryClass() : "", name: extending ? "" : e.target.elements.name.value.trim(), fields: list, save});
    project.classes = answer.classes;
    offerClasses(answer.class);
    rows().forEach(row => { row.dataset.object = answer.assigned[row.elements.key.value.trim()] || ""; });
    get("class-dialog").close();
    change();
    notice(t(!answer.complete ? "Some options are missing. The object field takes them from a select list, add them there." : extending ? "The class is up to date. Save the form to use it." : "The class is created. Save the form to use it."), answer.complete ? "success" : "warning");
  } catch (error) {
    get("class-problem").textContent = (error.field ? t("Field %d").replace("%d", error.field) + ": " : "") + error.message;
    get("class-problem").hidden = false;
  }
  get("class-save").disabled = false;
};
get("save").onclick = () => store(false);
get("publish").onclick = () => store(true);
get("load").onclick = () => {
  try {
    const loaded = JSON.parse(json.value), data = Array.isArray(loaded) ? loaded : loaded.fields;
    if (!Array.isArray(data) || data.length > 64 || data.some(f => !f || typeof f !== "object")) throw new Error();
    settings.stack.value = ["small", "large"].includes(loaded.stack) ? loaded.stack : "medium";
    fields.replaceChildren();
    data.forEach(f => append({...f, name: String(f.name ?? ""), kind: String(f.kind ?? "text"), label: String(f.label ?? ""), width: widths[f.width] ? f.width : 12,
      options: Array.isArray(f.options) ? f.options : [], checks: Array.isArray(f.checks) ? f.checks.map(String) : []}));
    change();
  } catch { get("problem").textContent = t("The definition is not a valid field list."); get("problem").hidden = false; }
};
get("export").onclick = () => {
  const link = document.createElement("a");
  link.download = (settings.key.value || "form") + ".json";
  link.href = URL.createObjectURL(new Blob([JSON.stringify(definition(), null, 2)], {type: "application/json"}));
  link.click();
  setTimeout(() => URL.revokeObjectURL(link.href), 1000);
};

(async () => {
  try {
    const me = await fetch("/admin/api/v1/auth/me", {credentials: "same-origin"});
    csrf = (await me.json()).csrf_token || "";
    await start();
    fill(project.forms.length ? await call("form?id=" + project.forms[0].id) : {});
  } catch (error) { notice(error.message, "error"); }
})();
