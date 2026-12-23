import { api } from "./api.js";
import { fill, h, toast } from "./dom.js";
import { explain } from "./errors.js";
import { bytes, count, duration, t } from "./i18n.js";

const wait = (ms) => new Promise((done) => setTimeout(done, ms));

export async function progressView(root, { go, alive }) {
  const title = h("h1", {});
  const name = h("p", { class: "lead" });
  const fillBar = h("i", {});
  const bar = h("div", { class: "bar", role: "progressbar", "aria-valuemin": 0, "aria-valuemax": 100 }, fillBar);
  const amount = h("p", { class: "num" });
  const current = h("p", { class: "mono quiet clip" });
  const sofar = h("div", { class: "sofar sheet" });
  const stop = h("button", { class: "btn", type: "button", onclick: () => api.cancel().catch((err) => toast(explain(err))) }, t("work.cancel"));
  fill(root, h("div", { class: "working" }, title, name, bar, amount, current, sofar, h("div", { class: "go" }, stop)));

  const speed = meter();
  let missing = 0;
  while (alive()) {
    let job;
    try {
      job = await api.job();
      missing = 0;
    } catch (err) {
      // One lost poll is nothing, several mean the app is gone.
      if (++missing > 4) {
        fill(root, h("p", { class: "note risk" }, explain(err)));
        return;
      }
      await wait(1000);
      continue;
    }
    if (!alive()) return;
    if (!job) return go("#/");
    if (job.state !== "running") return finish(job, go);
    draw(job);
    await wait(400);
  }

  function draw(job) {
    name.textContent = job.name;
    const p = job.check ?? job.rescue;
    const phase = job.rescue ? "rescue" : p.phase;
    title.textContent = t(`work.${phase}`);
    const inBytes = phase === "verifying" || phase === "rescue";
    const share = phase === "listing" || !p.total ? 0 : Math.min(1, p.done / p.total);
    fillBar.style.width = `${share * 100}%`;
    bar.setAttribute("aria-valuenow", Math.round(share * 100));
    bar.style.visibility = phase === "listing" ? "hidden" : "visible";

    if (phase === "listing") {
      amount.textContent = t("work.listed", { n: p.files, m: p.seen });
    } else {
      const show = inBytes ? bytes : count;
      const left = speed(phase, p.done, p.total);
      amount.textContent = [t("work.of", { done: show(p.done), total: show(p.total) }), left && t("work.left", { time: duration(left) })]
        .filter(Boolean).join(", ");
    }
    current.textContent = p.current || " ";

    sofar.hidden = !job.check || job.kind !== "check" || phase === "listing";
    if (!sofar.hidden) {
      fill(sofar,
        h("strong", {}, p.onlyHere ? t("work.sofar", { n: p.onlyHere, size: bytes(p.onlyHereBytes) }) : t("work.sofar.none")),
        h("p", { class: "quiet" }, t("work.keep")));
    }
  }
}

function finish(job, go) {
  if (job.state === "failed") toast(explain({ code: job.code, message: job.detail }));
  if (job.state === "cancelled") toast(t("work.cancelled"));
  if (job.kind === "remember") {
    if (job.state === "done") toast(t("drives.done", { name: job.name }));
    return go("#/drives");
  }
  if (job.kind === "rescue") {
    const { files, failed } = job.rescue;
    if (files > failed) toast(t("result.rescued", { n: files - failed }));
    if (failed) toast(t("result.rescue.failed", { n: failed }));
    return go("#/result");
  }
  return go(job.state === "done" ? "#/result" : "#/");
}

// meter estimates seconds left from the last half minute, since drives slow
// down on small files and an overall average would lag behind.
function meter() {
  let phase = "";
  let marks = [];
  return (now, done, total) => {
    const at = performance.now() / 1000;
    if (now !== phase) {
      phase = now;
      marks = [];
    }
    marks.push([at, done]);
    marks = marks.filter(([when]) => at - when < 30);
    const [since, before] = marks[0];
    if (at - since < 4 || done <= before) return null;
    return ((total - done) * (at - since)) / (done - before);
  };
}
