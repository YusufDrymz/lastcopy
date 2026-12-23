// h builds elements. Strings always become text nodes, so file names from a
// stranger's drive can never turn into markup.
export function h(tag, props, ...children) {
  const el = document.createElement(tag);
  for (const [key, value] of Object.entries(props ?? {})) {
    if (value == null || value === false) continue;
    if (key.startsWith("on")) el.addEventListener(key.slice(2), value);
    else if (key in el && key !== "list" && typeof value !== "string") el[key] = value;
    else el.setAttribute(key, value === true ? "" : value);
  }
  append(el, children);
  return el;
}

export function append(el, children) {
  for (const child of children.flat(Infinity)) {
    if (child == null || child === false) continue;
    el.append(child instanceof Node ? child : String(child));
  }
  return el;
}

export function fill(el, ...children) {
  el.replaceChildren();
  return append(el, children);
}

const paths = {
  drive: "M4 5h16v14H4zM4 14h16M16.5 16.5h.01",
  folder: "M3 6h6l2 2.5h10V19H3z",
  archive: "M4 4h16v4H4zM5.5 8v12h13V8M10 12h4",
  up: "M12 19V6M6 12l6-6 6 6",
  home: "M4 11l8-7 8 7v9h-5v-6H9v6H4z",
};

export function icon(name) {
  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  for (const [k, v] of Object.entries({
    viewBox: "0 0 24 24", width: 18, height: 18, fill: "none", stroke: "currentColor",
    "stroke-width": 1.7, "stroke-linecap": "round", "stroke-linejoin": "round", "aria-hidden": "true",
  })) svg.setAttribute(k, v);
  const path = document.createElementNS("http://www.w3.org/2000/svg", "path");
  path.setAttribute("d", paths[name]);
  svg.append(path);
  return svg;
}

export function toast(message) {
  const el = h("div", { class: "toast" }, message);
  document.getElementById("toasts").append(el);
  setTimeout(() => el.remove(), 7000);
}
