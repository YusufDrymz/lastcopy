import { api } from "./api.js";
import { fill, h, toast } from "./dom.js";
import { explain } from "./errors.js";
import { filesPanel } from "./files.js";
import { bytes, date, duration, getLang, t } from "./i18n.js";
import { pick } from "./picker.js";

const order = ["only_here", "unverified", "offline_copy", "likely_copy", "copied"];

export async function resultView(root, { go, home }) {
  let data;
  try {
    data = await api.result();
  } catch (err) {
    if (err.code === "no_result") return go("#/");
    throw err;
  }
  const { result, kinds } = data;
  const only = result.counts.only_here ?? { files: 0, bytes: 0 };
  const all = Object.values(result.counts).reduce((sum, c) => ({ files: sum.files + c.files, bytes: sum.bytes + c.bytes }), { files: 0, bytes: 0 });

  async function rescue(files) {
    const dest = await pick({ title: t("result.rescue.pick"), start: home });
    if (!dest) return;
    try {
      await api.rescue(result.id, dest, files);
      go("#/progress");
    } catch (err) {
      toast(explain(err));
    }
  }

  // The server only knows the folder name, people know it as their computer.
  const own = result.places.find((p) => p.path === home);
  if (own) {
    result.reasons?.forEach((r) => { r.names = r.names?.map((n) => (n === own.name ? t("start.home") : n)); });
    own.name = t("start.home");
  }

  const panel = h("section", { class: "files" });
  const main = only.files > 0 ? "" : " main";
  fill(root,
    h("section", { class: `verdict sheet tone-${result.verdict}` },
      h("h1", {}, t(result.verdict === "safe" && !result.target.whole ? "verdict.safe.folder" : `verdict.${result.verdict}`)),
      h("p", { class: "what" }, t(`verdict.${result.verdict}.what`, {
        name: result.target.name, n: result.verdict === "not_safe" ? only.files : all.files, size: bytes(only.bytes),
      })),
      all.files > 0 && strip(result.counts),
      reasons(result),
      h("div", { class: "row actions" },
        only.files > 0 && h("button", { class: "btn main", type: "button", onclick: () => rescue([]) }, t("result.rescue", { n: only.files })),
        h("a", { class: "btn", href: `api/report.html?lang=${getLang()}`, download: "" }, t("result.report")),
        h("a", { class: "btn", href: "api/report.csv", download: "" }, t("result.csv")),
        h("a", { class: `btn${main}`, href: "#/" }, t("result.again")))),
    h("p", { class: "quiet", style: "margin-top:14px" }, t("result.when", {
      n: all.files, date: date(result.finishedAt), time: duration((new Date(result.finishedAt) - new Date(result.startedAt)) / 1000),
    })),
    issues(result),
    all.files > 0 && panel);
  if (all.files > 0) await filesPanel(panel, { result, kinds, rescue, home });
}

// The whole drive as one strip. Slivers stay visible: a thousandth of a drive
// can be the only part that matters.
function strip(counts) {
  const parts = order.filter((s) => counts[s]?.files > 0);
  return h("div", {},
    h("div", { class: "strip", "aria-hidden": "true" },
      parts.map((s) => h("i", { class: `s-${s}`, style: `flex:${Math.max(counts[s].bytes, 1)} 1 0` }))),
    h("ul", { class: "legend" },
      parts.map((s) => h("li", {}, h("i", { class: `s-${s}` }),
        h("span", {}, t(`status.${s}`), " ", h("span", { class: "quiet num" }, t("files.summary", { n: counts[s].files, size: bytes(counts[s].bytes) })))))));
}

function reasons(result) {
  // The headline already says how many files are only here.
  const rest = result.reasons?.filter((r) => r.code !== "only_here") ?? [];
  return rest.length > 0 && h("ul", { class: "reasons" }, rest.map((r) =>
    h("li", { class: r.blocking ? "block" : "" }, t(`reason.${r.code}`, { n: r.files, size: bytes(r.bytes ?? 0), name: r.names?.join(", ") }))));
}

function issues(result) {
  const block = (title, list) => h("details", { class: "note", style: "margin-top:14px" },
    h("summary", {}, title),
    h("ul", { style: "margin-top:10px" }, list.slice(0, 200).map((i) =>
      h("li", { style: "overflow-wrap:anywhere" }, h("span", { class: "mono" }, i.path), " ",
        h("span", { class: "quiet" }, t(`issue.${i.reason}`), i.detail ? ` (${i.detail})` : "")))));
  return [
    result.issues?.length > 0 && block(t("result.issues"), result.issues),
    result.places.filter((p) => p.issues?.length > 0).map((p) =>
      block(t("result.place.issues", { n: p.issues.length, name: p.name }), p.issues)),
  ];
}
