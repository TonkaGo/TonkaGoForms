"use strict";
const kinds = ["text", "email", "tel", "url", "number", "date", "time", "datetime-local", "textarea", "checkbox", "select", "radio", "checkboxes"];
const multiple = kind => ["select", "radio", "checkboxes"].includes(kind);
const get = id => document.getElementById(id);
const fields = get("fields");
const json = get("json");
const error = document.querySelector("[role=alert]");
const rows = () => Array.from(fields.querySelectorAll("fieldset"));
const read = row => {
  const kind = row.querySelector("select").value;
  return {
    kind, name: row.elements.key.value, label: row.elements.label.value,
    required: row.elements.required.checked,
    ...(multiple(kind) && {options: row.elements.choices.value.split("\n").map(s => s.trim()).filter(Boolean)}),
  };
};
function valid(data) {
  if (!Array.isArray(data) || data.length < 1 || data.length > 64) return false;
  const keys = new Set();
  return data.every(f => {
    if (!f || !kinds.includes(f.kind) || typeof f.name !== "string" || !/^[a-zA-Z][a-zA-Z0-9_]{0,63}$/.test(f.name) ||
        keys.has(f.name) || typeof f.label !== "string" || !f.label.trim() || f.label.length > 80 ||
        typeof f.required !== "boolean" || Object.keys(f).some(key => !["name","kind","label","required","options"].includes(key))) return false;
    keys.add(f.name);
    return multiple(f.kind) ? Array.isArray(f.options) && f.options.length > 0 && f.options.length <= 100 &&
      f.options.every(v => typeof v === "string" && v.trim() && v.length <= 45 && !/[\r\n]/.test(v)) &&
      new Set(f.options.map(v => v.trim())).size === f.options.length : f.options === undefined;
  });
}
function render() {
  const list = rows();
  const data = list.map(read);
  const preview = get("preview");
  preview.replaceChildren();
  list.forEach((row, i) => {
    row.elements.choices.parentElement.hidden = !multiple(data[i].kind);
    row.querySelector("[data-step='-1']").disabled = i === 0;
    row.querySelector("[data-step='1']").disabled = i === list.length - 1;
    const {label, required, kind, options} = data[i];
    const line = document.createElement("label");
    line.textContent = label + (required ? " *" : "");
    if (kind === "radio" || kind === "checkboxes") {
      for (const value of options) {
        const choice = document.createElement("span");
        const input = document.createElement("input");
        input.type = kind === "radio" ? "radio" : "checkbox";
        input.disabled = true;
        choice.append(input, " " + value);
        line.append(choice);
      }
    } else {
      const input = document.createElement(["select","textarea"].includes(kind) ? kind : "input");
      if (kind === "select") options.forEach(value => input.add(new Option(value, value)));
      else if (kind !== "textarea") input.type = kind;
      input.disabled = true;
      line.append(input);
    }
    preview.append(line);
  });
  json.value = JSON.stringify(data,null,2);
  get("add").disabled = data.length >= 64;
  get("export").disabled = !valid(data) || new Blob([json.value]).size > 65536;
  error.hidden = !data.length || !get("export").disabled;
}
let dragged;
function append(f) {
  const row = get("row").content.firstElementChild.cloneNode(true);
  const select = row.querySelector("select");
  kinds.forEach(k => select.add(new Option(k,k)));
  select.value = f.kind;
  row.elements.key.value = f.name;
  row.elements.label.value = f.label;
  row.elements.required.checked = f.required;
  row.elements.choices.value = (f.options || []).join("\n");
  row.querySelector("[data-remove]").onclick = () => { row.remove(); render(); };
  row.querySelectorAll("[data-step]").forEach(button => button.onclick = () => {
    if (button.dataset.step === "-1") row.previousElementSibling?.before(row);
    else row.nextElementSibling?.after(row);
    render();
  });
  row.ondragstart = e => { dragged = row; e.dataTransfer.setData("text/plain", f.name); };
  row.ondragover = e => { if (dragged && dragged !== row) { e.preventDefault(); row.classList.add("target"); } };
  row.ondragleave = () => row.classList.remove("target");
  row.ondrop = e => {
    e.preventDefault();
    if (dragged && dragged !== row) {
      if (rows().indexOf(dragged) < rows().indexOf(row)) row.after(dragged);
      else row.before(dragged);
      render();
    }
    row.classList.remove("target");
  };
  row.ondragend = () => { dragged = undefined; rows().forEach(r => r.classList.remove("target")); };
  fields.append(row);
}
fields.onsubmit = e => e.preventDefault();
fields.oninput = render;
get("add").onclick = () => {
  let i = 1;
  while (rows().some(row => row.elements.key.value === "field" + i)) i++;
  append({kind:"text",name:"field"+i,label:"",required:false});
  render();
  fields.lastElementChild.elements.label.focus();
};
get("load").onclick = () => {
  try {
    const data = JSON.parse(json.value);
    if (!valid(data) || new Blob([json.value]).size > 65536) throw new Error();
    fields.replaceChildren();
    data.forEach(append);
    render();
  } catch { error.hidden = false; }
};
json.oninput = () => { get("export").disabled = true; };
get("export").onclick = () => {
  const link = document.createElement("a");
  link.download = "form.json";
  link.href = URL.createObjectURL(new Blob([json.value], {type:"application/json"}));
  link.click();
  setTimeout(() => URL.revokeObjectURL(link.href), 1000);
};
render();
