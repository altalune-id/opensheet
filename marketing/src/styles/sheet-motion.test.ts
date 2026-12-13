import { existsSync, readdirSync, readFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { describe, expect, it } from "vite-plus/test";

const path = resolve(import.meta.dirname, "sheet-motion.css");
const css = existsSync(path) ? readFileSync(path, "utf8") : "";
const flat = css.replace(/\s+/g, " ");
const rules = [...flat.matchAll(/([^{}]+)\{([^{}]*)\}/g)].map(([, sel, body]) => ({
  selector: sel!.trim(),
  body: body!,
}));

const keyframes = ["type-line", "row-insert"];

const shown = [
  { selector: ".new-row.is-inserted", visible: /visibility: visible/ },
  { selector: ".pop.is-shown", visible: /opacity: 1/ },
  { selector: ".sheet-row.is-selected", visible: /background-color: var\(--row-hl\)/ },
  { selector: ".rotator-mark.is-on", visible: /background-size: 100% 30%/ },
];

describe("sheet-motion.css", () => {
  it("types no pixel inset geometry", () => {
    expect(css.length).toBeGreaterThan(0);
    expect(css).not.toMatch(/inset\(\s*\d+px/);
  });

  it.each(keyframes)("defines the %s keyframes", (name) => {
    expect(css).toMatch(new RegExp(`@keyframes ${name}\\s*\\{`));
  });

  it.each(shown)(
    "$selector sets its visible value outside an animation",
    ({ selector, visible }) => {
      const rule = rules.find((r) => r.selector === selector);
      expect(rule, selector).toBeDefined();
      expect(rule!.body).toMatch(visible);
      expect(rule!.body).not.toMatch(/animation/);
    },
  );

  it("animates a server-rendered state only under the timeline class", () => {
    const animated = rules.filter(
      (r) =>
        /animation\s*:/.test(r.body) && shown.some(({ selector }) => r.selector.includes(selector)),
    );
    for (const rule of animated) expect(rule.selector).toContain(".is-live");
  });

  it("keeps no morph stage", () => {
    expect(css).not.toMatch(/sheet-stage|stage-|morph-ghost|row-to-card|ghost-out/);
  });

  it("defines only classes some component uses", () => {
    const src = resolve(import.meta.dirname, "..");
    const vue = (readdirSync(src, { recursive: true }) as string[])
      .filter((f) => f.endsWith(".vue"))
      .map((f) => readFileSync(join(src, f), "utf8"))
      .join("\n");
    const classes = new Set([...css.matchAll(/\.([a-z][\w-]*)/g)].map((m) => m[1]!));
    for (const name of classes)
      expect(vue, name).toMatch(new RegExp(`(?<![\\w-])${name}(?![\\w-])`));
  });
});
