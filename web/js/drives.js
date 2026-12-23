import { api } from "./api.js";
import { fill, h, toast } from "./dom.js";
import { explain } from "./errors.js";
import { bytes, date, t } from "./i18n.js";
import { pick } from "./picker.js";

export async function drivesView(root, { go }) {
  const drives = await api.drives();
  const again = () => drivesView(root, { go });
  const attempt = async (work) => {
    try {
      await work();
      await again();
    } catch (err) {
      toast(explain(err));
    }
  };

  async function add() {
    const path = await pick({ title: t("drives.pick") });
    if (!path) return;
    const name = await ask(t("drives.name"), path.replace(/[\\/]+$/, "").split(/[\\/]/).pop());
    if (name === null) return;
    try {
      await api.remember(path, name);
      go("#/progress");
    } catch (err) {
      toast(explain(err));
    }
  }

  fill(root,
    h("h1", {}, t("drives.title")),
    h("p", { class: "lead" }, t("drives.lead")),
    h("div", { class: "go" }, h("button", { class: "btn main", type: "button", onclick: add }, t("drives.add"))),
    drives.length === 0 && h("p", { class: "quiet", style: "margin-top:28px" }, t("drives.none")),
    h("ul", { class: "shelf" }, drives.map((d) => h("li", { class: "sheet row" },
      h("div", { class: "grow" },
        h("h2", {}, d.name),
        h("p", { class: "quiet num" }, t("drives.meta", { n: d.files, size: bytes(d.bytes), date: date(d.scannedAt) })),
        d.skipped > 0 && h("p", {}, h("span", { class: "tag care" }, t("drives.skipped", { n: d.skipped })))),
      h("button", { class: "btn", type: "button", onclick: async () => {
        const name = await ask(t("drives.name"), d.name);
        if (name) attempt(() => api.renameDrive(d.id, name));
      } }, t("drives.rename")),
      h("button", { class: "btn danger", type: "button", onclick: async () => {
        if (await sure(t("drives.forget.sure", { name: d.name }), t("drives.forget"))) attempt(() => api.forgetDrive(d.id));
      } }, t("drives.forget"))))));
}

function modal(build) {
  return new Promise((resolve) => {
    const dialog = h("dialog", { style: "width:min(460px, calc(100vw - 32px))", oncancel: () => done(null) });
    function done(value) {
      dialog.close();
      dialog.remove();
      resolve(value);
    }
    fill(dialog, build(done));
    document.body.append(dialog);
    dialog.showModal();
  });
}

const ask = (question, value) => modal((done) => {
  const input = h("input", { type: "text", value, style: "width:100%", "aria-label": question });
  return h("form", { onsubmit: (e) => { e.preventDefault(); if (input.value.trim()) done(input.value.trim()); } },
    h("header", {}, h("h2", {}, question)),
    h("div", { style: "padding:4px 24px 20px" }, input),
    h("footer", {},
      h("button", { class: "btn", type: "button", onclick: () => done(null) }, t("pick.cancel")),
      h("button", { class: "btn main", type: "submit" }, t("save"))));
});

const sure = (question, action) => modal((done) => [
  h("header", { style: "padding-bottom:20px" }, h("p", {}, question)),
  h("footer", {},
    h("button", { class: "btn", type: "button", onclick: () => done(false) }, t("pick.cancel")),
    h("button", { class: "btn danger", type: "button", onclick: () => done(true) }, action)),
]);
