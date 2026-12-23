import en from "./en.js";
import tr from "./tr.js";

const all = { en, tr };
let lang = "en";
let plural, number, precise;

export function setLang(next) {
  lang = all[next] ? next : "en";
  try {
    localStorage.setItem("lang", lang);
  } catch { /* private window, keep it for this visit */ }
  plural = new Intl.PluralRules(lang);
  number = new Intl.NumberFormat(lang);
  precise = new Intl.NumberFormat(lang, { minimumFractionDigits: 1, maximumFractionDigits: 1 });
  document.documentElement.lang = lang;
}

export const getLang = () => lang;

export function initLang() {
  let saved = null;
  try {
    saved = localStorage.getItem("lang");
  } catch { /* same as above */ }
  setLang(saved ?? navigator.language.slice(0, 2));
}

// t looks a text up and fills {placeholders}. A text with one/other forms is
// chosen by n.
export function t(key, params = {}) {
  let text = all[lang][key] ?? en[key] ?? key;
  if (typeof text === "object") text = text[plural.select(params.n ?? 0)] ?? text.other;
  return text.replace(/\{(\w+)\}/g, (_, name) => {
    const v = params[name];
    return typeof v === "number" ? number.format(v) : v ?? "";
  });
}

export const has = (key) => key in en;

export const count = (n) => number.format(n);

export function bytes(n) {
  if (n < 1000) return `${number.format(n)} B`;
  const units = ["kB", "MB", "GB", "TB", "PB"];
  let i = -1;
  do {
    n /= 1000;
    i++;
  } while (n >= 999.5 && i < units.length - 1);
  return `${n < 10 ? precise.format(n) : number.format(Math.round(n))} ${units[i]}`;
}

export const date = (iso) => new Intl.DateTimeFormat(lang, { dateStyle: "medium" }).format(new Date(iso));

export function duration(seconds) {
  if (seconds < 60) return t("time.seconds", { n: Math.max(1, Math.round(seconds)) });
  if (seconds < 3600) return t("time.minutes", { n: Math.round(seconds / 60) });
  const h = Math.floor(seconds / 3600);
  return t("time.hours", { n: h, m: Math.round((seconds - h * 3600) / 60) });
}
