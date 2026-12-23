import { has, t } from "./i18n.js";

export function explain(err) {
  if (err.code === "gone") return t("gone");
  const key = `error.${err.code}`;
  return has(key) ? t(key, { detail: err.message }) : t("error.failed", { detail: err.message ?? String(err) });
}
