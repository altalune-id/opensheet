import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vite-plus/test";

const here = import.meta.dirname;
const read = (path: string) => readFileSync(resolve(here, path));

describe("brand mark", () => {
  it("uses the console's own mark, byte for byte", () => {
    for (const file of ["apple-touch-icon.png", "favicon-32x32.png"])
      expect(
        read(`../public/${file}`).equals(read(`../../internal/web/static/${file}`)),
        file,
      ).toBe(true);
  });

  it("ships the console's SVG mark, byte for byte", () => {
    expect(
      read("../public/opensheet-mark-16.svg").equals(
        read("../../internal/web/static/opensheet-mark-16.svg"),
      ),
    ).toBe(true);
  });

  it("is the mark the console header draws", () => {
    const nav = read("../../internal/web/templates/nav.go").toString();
    expect(nav).toContain('brandIcon = "opensheet-mark-16.svg"');
    expect(read("pages/HomePage.vue").toString()).toContain("opensheet-mark-16.svg");
  });
});
