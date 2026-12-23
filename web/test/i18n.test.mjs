import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { test } from "node:test";
import en from "../js/en.js";
import tr from "../js/tr.js";

const forms = (v) => (typeof v === "object" ? Object.values(v) : [v]);
const slots = (v) => [...new Set(forms(v).join(" ").match(/\{\w+\}/g) ?? [])].sort();

test("both languages have the same texts with the same slots", () => {
  assert.deepEqual(Object.keys(tr).sort(), Object.keys(en).sort());
  for (const key of Object.keys(en)) assert.deepEqual(slots(tr[key]), slots(en[key]), key);
});

test("every text the code asks for exists", () => {
  const dir = new URL("../js/", import.meta.url);
  for (const name of readdirSync(dir)) {
    for (const [, key] of readFileSync(new URL(name, dir), "utf8").matchAll(/\bt\("([\w.]+)"/g)) {
      assert.ok(key in en, `${name}: ${key}`);
    }
  }
});

test("every code the server can send has a text", () => {
  for (const key of ["verdict.safe", "verdict.likely", "verdict.not_safe", "verdict.incomplete", "verdict.nothing"]) {
    assert.ok(key in en && `${key}.what` in en, key);
  }
  for (const code of ["only_here", "unverified", "not_examined", "quick", "offline", "unsure_disk", "same_disk", "trash", "links", "empty", "forks", "reused"]) {
    assert.ok(`reason.${code}` in en, code);
  }
  for (const code of ["unreadable", "online_only", "other_volume", "unsupported", "changed", "resource_fork"]) assert.ok(`issue.${code}` in en, code);
  for (const code of ["same_disk", "inside_source", "same_drive", "no_access"]) assert.ok(`reject.${code}` in en, code);
});

test("no text is left unused", () => {
  const dir = new URL("../js/", import.meta.url);
  const code = readdirSync(dir).filter((n) => !["en.js", "tr.js"].includes(n)).map((n) => readFileSync(new URL(n, dir), "utf8")).join("\n");
  const built = ["verdict.", "reason.", "reject.", "status.", "issue.", "error.", "files.kind.", "work."];
  for (const key of Object.keys(en)) {
    if (!built.some((b) => key.startsWith(b))) assert.ok(code.includes(`"${key}"`), `unused: ${key}`);
  }
});
