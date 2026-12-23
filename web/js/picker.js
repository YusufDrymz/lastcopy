import { api } from "./api.js";
import { append, fill, h, icon } from "./dom.js";
import { t } from "./i18n.js";
import { explain } from "./errors.js";

// pick asks for a folder on this machine. The browser's own file dialog hides
// real paths, so this one is served by the app. Resolves to null if cancelled.
export function pick({ title, archives = false, start = "" }) {
  return new Promise((resolve) => {
    let current = "";
    const spots = h("div", { class: "spots" });
    const entries = h("div", { class: "entries" });
    const path = h("p", { class: "path mono quiet" });
    const choose = h("button", { class: "btn main", type: "button", onclick: () => close(current) }, t("pick.choose"));
    const dialog = h("dialog", { "aria-label": title, oncancel: () => close(null) },
      h("header", {}, h("h2", {}, title)),
      path,
      h("div", { class: "picker" }, spots, entries),
      h("footer", {}, h("button", { class: "btn", type: "button", onclick: () => close(null) }, t("pick.cancel")), choose));

    function close(value) {
      dialog.close();
      dialog.remove();
      resolve(value);
    }

    const item = (name, label, onclick) => h("button", { class: "item", type: "button", onclick }, icon(name), label);

    async function open(dir) {
      let data;
      try {
        data = await api.browse(dir);
      } catch (err) {
        fill(entries, h("p", { class: "note risk" }, explain(err)));
        return;
      }
      current = data.path;
      path.textContent = data.path;
      fill(entries,
        data.parent && item("up", t("pick.up"), () => open(data.parent)),
        data.entries.filter((e) => archives || !e.archive).map((e) =>
          item(e.archive ? "archive" : "folder", e.name, () => (e.archive ? close(e.path) : open(e.path)))),
        data.entries.length === 0 && h("p", { class: "empty" }, t("pick.empty")));
      entries.scrollTop = 0;
    }

    document.body.append(dialog);
    dialog.showModal();
    open(start);
    // Asking the system about its drives takes a moment, home is always there.
    fill(spots, item("home", t("pick.home"), () => open("")));
    api.volumes()
      .then((volumes) => append(spots, volumes.map((v) => item("drive", v.name, () => open(v.mount)))))
      .catch((err) => append(spots, [explain(err)]));
  });
}
