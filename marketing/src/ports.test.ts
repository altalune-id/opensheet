// @vitest-environment node
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vite-plus/test";
import config from "../vite.config";

describe("dev ports", () => {
  it("runs storybook on 6010 and refuses another port", () => {
    const pkg = JSON.parse(readFileSync(resolve(import.meta.dirname, "../package.json"), "utf8"));
    expect(pkg.scripts.storybook).toBe("storybook dev -p 6010 --exact-port");
  });

  it("previews on 4175 and refuses another port", async () => {
    const resolved =
      typeof config === "function"
        ? await config({ command: "serve", mode: "production" })
        : await config;
    expect(resolved.preview?.port).toBe(4175);
    expect(resolved.preview?.strictPort).toBe(true);
  });
});
