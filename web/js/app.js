import { api } from "./api.js";
import { fill, h, toast } from "./dom.js";
import { drivesView } from "./drives.js";
import { explain } from "./errors.js";
import { getLang, initLang, setLang, t } from "./i18n.js";
import { progressView } from "./progress.js";
import { resultView } from "./result.js";
import { startView } from "./start.js";

const views = { "#/": startView, "#/progress": progressView, "#/result": resultView, "#/drives": drivesView };
const root = document.getElementById("view");
let shown = 0;
let home = "";

const go = (hash) => {
  if (location.hash === hash) render();
  else location.hash = hash;
};

async function render() {
  const hash = views[location.hash] ? location.hash : "#/";
  const turn = ++shown;
  drawTop(hash);
  // Each view draws into its own box, so a slow one that lost its turn cannot
  // paint over the next.
  const box = h("div", {});
  fill(root, box);
  window.scrollTo(0, 0);
  try {
    await views[hash](box, { go, home, alive: () => turn === shown });
  } catch (err) {
    if (turn === shown) fill(box, h("p", { class: "note risk" }, explain(err)));
  }
}

function drawTop(hash) {
  document.title = `lastcopy: ${t(hash === "#/drives" ? "nav.drives" : "start.title")}`;
  const link = (to, label, on) => h("a", { href: to, "aria-current": on ? "page" : null }, label);
  const other = getLang() === "tr" ? "en" : "tr";
  fill(document.getElementById("top"),
    h("span", { class: "brand" }, "lastcopy"),
    h("nav", {}, link("#/", t("nav.check"), hash !== "#/drives"), link("#/drives", t("nav.drives"), hash === "#/drives")),
    h("div", { class: "side" },
      h("button", { class: "btn plain", type: "button", lang: other, onclick: () => { setLang(other); render(); } }, other === "tr" ? "Türkçe" : "English"),
      h("button", { class: "btn plain", type: "button", onclick: quit }, t("nav.quit"))));
}

async function quit() {
  try {
    await api.quit();
  } catch (err) {
    toast(explain(err));
    return;
  }
  shown++;
  fill(document.getElementById("top"), h("span", { class: "brand" }, "lastcopy"));
  fill(root, h("p", { class: "lead" }, t("quit.done")));
}

initLang();
try {
  const state = await api.state();
  home = state.home;
  if (state.job?.state === "running") history.replaceState(null, "", "#/progress");
  else if (location.hash === "#/progress") history.replaceState(null, "", state.hasResult ? "#/result" : "#/");
} catch (err) {
  toast(explain(err));
}
addEventListener("hashchange", render);
render();
