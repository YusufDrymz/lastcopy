import { api } from "./api.js";
import { fill, h, icon, toast } from "./dom.js";
import { explain } from "./errors.js";
import { bytes, date, t } from "./i18n.js";

const pageSize = 60;
const kindOrder = ["photo", "video", "audio", "document", "archive", "other"];
const statuses = ["only_here", "unverified", "offline_copy", "likely_copy", "copied"];

export async function filesPanel(root, { result, kinds, rescue, home }) {
  const present = statuses.filter((s) => result.counts[s]?.files > 0);
  if (present.length === 0) return;
  const view = { status: present[0], kind: "", dir: "", q: "", sort: "size", grid: false, offset: 0 };
  view.grid = view.status === "only_here" && kinds.photo?.files > 0 && kinds.photo.files >= (result.counts.only_here.files / 2);
  if (view.grid) view.kind = "photo";
  const picked = new Set();
  let request = 0;

  const head = h("div", { class: "row" });
  const tools = h("div", { class: "row tools" });
  const place = h("div", {});
  const body = h("div", {});
  const more = h("div", { class: "more" });
  const bar = h("div", { class: "pickbar", hidden: true });
  const search = h("input", { type: "search", class: "grow", placeholder: t("files.search"), "aria-label": t("files.search") });
  let typing;
  search.addEventListener("input", () => {
    clearTimeout(typing);
    typing = setTimeout(() => change({ q: search.value }), 200);
  });
  fill(root, head, tools, place, body, more, bar);

  const short = (path) => (home && path.startsWith(home) ? `~${path.slice(home.length)}` : path);
  const isSmaller = (s) => s.width * s.height < s.sourceWidth * s.sourceHeight;

  const chip = (label, on, onclick) => h("button", { class: "chip", type: "button", "aria-pressed": String(on), onclick }, label);

  function change(next) {
    Object.assign(view, next, { offset: 0 });
    if (next.status && next.status !== "only_here") Object.assign(view, { kind: "", grid: false });
    return load();
  }

  function drawTools() {
    fill(head,
      h("h2", { style: "margin-right:auto" }, t("files.title")),
      present.length > 1 && h("div", { class: "chips" }, present.map((s) => chip(t(`status.${s}`), view.status === s, () => change({ status: s, dir: "" })))));
    const some = kindOrder.filter((k) => kinds[k]?.files > 0);
    fill(tools,
      view.status === "only_here" && some.length > 1 && h("div", { class: "chips" },
        chip(t("files.kind.all"), view.kind === "", () => change({ kind: "", grid: false })),
        some.map((k) => chip(`${t(`files.kind.${k}`)} ${kinds[k].files}`, view.kind === k, () => change({ kind: k, grid: k === "photo" })))),
      search,
      view.kind === "photo" && h("div", { class: "chips" },
        chip(t("files.grid"), view.grid, () => change({ grid: true })),
        chip(t("files.list"), !view.grid, () => change({ grid: false }))),
      h("div", { class: "chips" },
        chip(t("files.bysize"), view.sort === "size", () => change({ sort: "size" })),
        chip(t("files.byname"), view.sort === "", () => change({ sort: "" }))));
  }

  async function load() {
    const turn = ++request;
    const focused = document.activeElement === search;
    const params = { status: view.status, kind: view.kind, dir: view.dir, q: view.q, sort: view.sort };
    let page, folders;
    try {
      [page, folders] = await Promise.all([
        api.files({ ...params, offset: view.offset, limit: pageSize }),
        view.offset === 0 && !view.q ? api.folders(params) : [],
      ]);
    } catch (err) {
      toast(explain(err));
      return;
    }
    if (turn !== request) return;
    if (view.offset === 0) {
      drawTools();
      if (focused) search.focus();
      drawPlace(page, folders);
      fill(body, page.total === 0 && h("p", { class: "empty" }, t("files.none")),
        page.total > 0 && h("ul", { class: view.grid ? "shots" : "list sheet" }));
    }
    body.querySelector("ul")?.append(...page.files.map(view.grid ? shot : line));
    const shown = view.offset + page.files.length;
    fill(more, shown < page.total && h("button", {
      class: "btn", type: "button", onclick: () => { view.offset = shown; load(); },
    }, t("files.more")));
  }

  function drawPlace(page, folders) {
    const steps = view.dir ? view.dir.split("/") : [];
    fill(place,
      h("div", { class: "row crumbs" },
        h("button", { type: "button", onclick: () => change({ dir: "" }) }, t("files.root")),
        steps.map((s, i) => ["/", h("button", { type: "button", onclick: () => change({ dir: steps.slice(0, i + 1).join("/") }) }, s)]),
        h("span", { class: "quiet num", style: "margin-left:auto" }, t("files.summary", { n: page.total, size: bytes(page.bytes) }))),
      folders.length > 0 && h("div", { class: "folders" }, folders.slice(0, 12).map((f) =>
        h("button", { class: "folder", type: "button", onclick: () => change({ dir: f.path }) },
          h("b", { class: "clip" }, f.name), h("small", { class: "num" }, t("files.summary", { n: f.files, size: bytes(f.bytes) }))))));
  }

  function tick(f) {
    return f.status === "only_here" && h("input", {
      type: "checkbox", checked: picked.has(f.i), "aria-label": f.rel,
      onchange: (e) => {
        if (e.target.checked) picked.add(f.i);
        else picked.delete(f.i);
        drawBar();
      },
    });
  }

  const show = (f, which) => api.reveal(f.i, which).catch((err) => toast(explain(err)));

  function line(f) {
    const cut = f.rel.lastIndexOf("/");
    return h("li", {},
      tick(f) || h("span", { class: "quiet" }, icon(f.kind === "archive" ? "archive" : "drive")),
      h("div", { class: "grow" },
        h("div", { class: "name" }, f.rel.slice(cut + 1)),
        cut > 0 && h("div", { class: "hint" }, f.rel.slice(0, cut)),
        f.detail && h("div", { class: "hint", style: "color:var(--risk)" }, f.detail),
        f.copy && h("div", { class: "hint" }, copyLine(f)),
        f.similar && h("div", { class: "hint" }, h("button", { type: "button", onclick: () => show(f, "similar") }, similarLine(f.similar)))),
      h("div", { class: "meta num" }, bytes(f.size), h("div", { class: "quiet" }, date(f.modTime))),
      h("button", { class: "btn plain", type: "button", onclick: () => show(f, "source") }, t("files.show")));
  }

  const at = (c) => (c.inner ? `${short(c.path)} > ${c.inner}` : short(c.path));

  function copyLine(f) {
    const place = result.places[f.copy.place];
    const text = t("files.copy", { path: at(f.copy) });
    if (place?.drive) return `${place.name}: ${f.copy.path}`;
    return h("button", { type: "button", onclick: () => show(f, "copy") }, text);
  }

  function similarLine(s) {
    return t(isSmaller(s) ? "files.smaller" : "files.lookalike", {
      path: at(s), w: `${s.width}`, h: `${s.height}`, sw: `${s.sourceWidth}`, sh: `${s.sourceHeight}`,
    });
  }

  function shot(f) {
    const name = f.rel.slice(f.rel.lastIndexOf("/") + 1);
    const ext = name.includes(".") ? name.split(".").pop().toUpperCase() : "";
    return h("li", {}, h("figure", { class: "shot sheet" },
      h("button", { class: "open", type: "button", title: f.rel, onclick: () => show(f, "source") },
        h("span", { class: "pic" }, h("span", {}, ext),
          f.thumb && h("img", { src: `/api/thumb/${f.i}`, loading: "lazy", alt: name, onerror: (e) => e.target.remove() }))),
      tick(f),
      h("figcaption", {},
        h("div", { class: "clip" }, name),
        h("div", { class: "quiet num" }, `${bytes(f.size)}, ${date(f.modTime)}`),
        f.similar && isSmaller(f.similar) && h("div", { title: similarLine(f.similar) }, h("span", { class: "tag care" }, t("files.tag"))))));
  }

  function drawBar() {
    bar.hidden = picked.size === 0;
    fill(bar,
      h("span", {}, t("files.selected", { n: picked.size })),
      h("button", { class: "btn", type: "button", onclick: () => { picked.clear(); drawBar(); body.querySelectorAll("input").forEach((i) => { i.checked = false; }); } }, t("files.clear")),
      h("button", { class: "btn main", type: "button", onclick: () => rescue([...picked]) }, t("files.rescue")));
  }

  await load();
}
