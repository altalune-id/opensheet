import { readdirSync, readFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { describe, expect, it } from "vite-plus/test";

const src = resolve(import.meta.dirname, "..");
const mocks = join(src, "mocks");
const files = [
  join(src, "components", "QueryPlayground.vue"),
  ...readdirSync(mocks)
    .filter((name) => !name.endsWith(".test.ts"))
    .map((name) => join(mocks, name)),
];
const banned = ["fetch(", "XMLHttpRequest", "sendBeacon", "WebSocket", "EventSource"];

describe("no network", () => {
  it.each(files)("%s makes no network call", (file) => {
    const text = readFileSync(file, "utf8");
    for (const word of banned) expect(text, word).not.toContain(word);
  });
});
