import { api } from "./api.js";
import { fill, h, icon, toast } from "./dom.js";
import { explain } from "./errors.js";
import { bytes, date, t } from "./i18n.js";
import { pick } from "./picker.js";

// Kept outside the view so that switching language or tabs loses nothing.
const choice = { source: null, name: "", folders: [], places: new Set(), drives: new Set(), photos: true, quick: false, touched: false };

const baseName = (path) => path.replace(/[\\/]+$/, "").split(/[\\/]/).pop() || path;

export async function startView(root, { home, go }) {
  let [volumes, remembered] = await Promise.all([api.volumes(), api.drives()]);
  const system = volumes.find((v) => v.system);
  let extra = choice.folders;
  let sources = externalOf(volumes);
  let customSource = choice.source && !sources.some((v) => v.mount === choice.source) ? choice.source : null;
  let check = null; // what the server says about every possible place

  const drives = h("div", { class: "drives" });
  const where = h("section", { class: "step" });
  const action = h("div", { class: "go" });
  fill(root,
    h("h1", {}, t("start.title")),
    h("p", { class: "lead" }, t("start.lead")),
    h("section", { class: "step" }, h("h2", {}, t("start.which")), drives),
    where, action);

  function externalOf(list) {
    return list.filter((v) => !v.system);
  }

  function driveCard(v) {
    const used = v.total - v.free;
    const shared = system && v.disks?.some((d) => system.disks?.includes(d));
    return h("label", { class: "drive sheet" },
      radio(v.mount, v.name),
      h("span", { class: "name" }, v.name),
      h("span", { class: "meter" }, h("i", { style: `width:${v.total ? (100 * used) / v.total : 0}%` })),
      h("span", { class: "quiet num" }, t("start.free", { used: bytes(used), total: bytes(v.total) })),
      h("span", { class: "mono clip" }, v.mount),
      shared && h("span", {}, h("span", { class: "tag care" }, t("start.same"))));
  }

  function radio(path, name) {
    return h("input", {
      type: "radio", name: "source", value: path, checked: choice.source === path, "aria-label": name,
      onchange: () => select(path, name),
    });
  }

  function drawDrives() {
    fill(drives,
      sources.map(driveCard),
      customSource && h("label", { class: "drive sheet" },
        radio(customSource, baseName(customSource)),
        h("span", { class: "name" }, baseName(customSource)),
        h("span", { class: "mono", style: "overflow-wrap:anywhere" }, customSource)),
      h("button", { class: "drive add", type: "button", onclick: chooseFolder },
        h("span", { class: "row" }, icon("folder"), h("span", { class: "name" }, t("start.folder"))),
        h("span", { class: "quiet" }, t("start.folder.why"))));
    if (sources.length === 0) {
      drives.append(h("p", { class: "quiet", style: "align-self:center" }, t("start.none"), " ",
        h("button", { class: "btn plain", type: "button", onclick: refresh }, t("start.refresh"))));
    }
  }

  async function refresh() {
    volumes = await api.volumes();
    sources = externalOf(volumes);
    drawDrives();
  }

  async function chooseFolder() {
    const path = await pick({ title: t("start.pick.source") });
    if (!path) return;
    if (!sources.some((v) => v.mount === path)) customSource = path;
    select(path, baseName(path));
    drawDrives();
  }

  async function select(path, name) {
    choice.source = path;
    choice.name = name;
    await review();
  }

  // Everything that could hold a copy, whether or not it is allowed to count.
  function candidates() {
    return [
      { key: home, name: t("start.home"), why: t("start.home.why", { path: home }) },
      ...sources.filter((v) => v.mount !== choice.source).map((v) => ({ key: v.mount, name: v.name, why: t("start.attached") })),
      ...extra.map((path) => ({ key: path, name: baseName(path), why: path })),
      ...remembered.map((d) => ({ drive: d.id, name: d.name, why: t("start.seen", { date: date(d.scannedAt) }) })),
    ];
  }

  async function review() {
    if (!choice.source) {
      drawPlaces();
      return;
    }
    try {
      check = await api.preview({
        source: choice.source, places: candidates().filter((c) => c.key).map((c) => c.key), drives: remembered.map((d) => d.id),
      });
    } catch (err) {
      check = null;
      fill(where, h("p", { class: "note risk" }, explain(err)));
      fill(action);
      return;
    }
    const usable = candidates().filter((c) => !rejection(c));
    if (!choice.touched) {
      choice.places = new Set(usable.filter((c) => c.key).map((c) => c.key));
      choice.drives = new Set(usable.filter((c) => c.drive).map((c) => c.drive));
    }
    drawPlaces();
  }

  function rejection(c) {
    return check?.rejected.find((r) => (c.drive ? r.drive === c.drive : !r.drive && r.path === c.key));
  }

  function warning(c) {
    const place = check?.places.find((p) => (c.drive ? p.drive?.id === c.drive : p.path === c.key));
    if (place?.sameDisk) return t("place.same_disk");
    if (place?.unsure) return t("place.unsure");
    return null;
  }

  function drawPlaces() {
    if (!choice.source) {
      fill(where);
      fill(action);
      return;
    }
    fill(where,
      h("h2", {}, t("start.where")),
      h("ul", { class: "places sheet" },
        candidates().map((c) => {
          const no = rejection(c);
          const set = c.drive ? choice.drives : choice.places;
          const id = c.drive ?? c.key;
          return h("li", {}, h("label", { class: no ? "place off" : "place" },
            h("input", {
              type: "checkbox", disabled: Boolean(no), checked: !no && set.has(id),
              onchange: (e) => {
                choice.touched = true;
                if (e.target.checked) set.add(id);
                else set.delete(id);
                drawAction();
              },
            }),
            h("span", { class: "grow" },
              h("span", { class: "name" }, c.name),
              h("span", { class: "quiet", style: "display:block;overflow-wrap:anywhere" }, c.why),
              no && h("span", { class: "why" }, t(`reject.${no.reason}`)),
              !no && warning(c) && h("span", { class: "why" }, warning(c)))));
        }),
        h("li", { class: "add" }, h("button", { class: "btn", type: "button", onclick: addPlace }, icon("folder"), t("start.add")))),
      h("div", { class: "options" },
        option("photos", t("start.photos"), t("start.photos.why")),
        option("quick", t("start.quick"), t("start.quick.why"))));
    drawAction();
  }

  function option(key, label, why) {
    return h("label", {},
      h("input", { type: "checkbox", checked: choice[key], onchange: (e) => { choice[key] = e.target.checked; } }),
      h("span", {}, label, h("small", {}, why)));
  }

  async function addPlace() {
    const path = await pick({ title: t("start.pick.place"), archives: true });
    if (!path) return;
    if (!candidates().some((c) => c.key === path)) extra.push(path);
    choice.places.add(path);
    await review();
  }

  function chosen() {
    const ok = candidates().filter((c) => !rejection(c));
    return {
      places: ok.filter((c) => c.key && choice.places.has(c.key)).map((c) => c.key),
      drives: ok.filter((c) => c.drive && choice.drives.has(c.drive)).map((c) => c.drive),
    };
  }

  function drawAction() {
    const { places, drives: ids } = chosen();
    fill(action, h("button", {
      class: "btn main", type: "button", disabled: places.length + ids.length === 0, onclick: begin,
    }, t("start.go", { name: choice.name })));
  }

  async function begin() {
    try {
      await api.check({ source: choice.source, ...chosen(), photos: choice.photos, quick: choice.quick });
      go("#/progress");
    } catch (err) {
      toast(explain(err));
    }
  }

  drawDrives();
  await review();
}
