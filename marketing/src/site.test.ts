import { existsSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vite-plus/test";
import { isNoindex, pageUrl, site } from "./site";

describe("site", () => {
  it("builds absolute page urls under the base", () => {
    expect(site.pages.map(pageUrl)).toEqual([
      "https://altalune.id/opensheet/",
      "https://altalune.id/opensheet/id/",
    ]);
  });

  it("keeps noindex on unless the value is exactly false", () => {
    expect(isNoindex(undefined)).toBe(true);
    expect(isNoindex("1")).toBe(true);
    expect(isNoindex("")).toBe(true);
    expect(isNoindex("false")).toBe(false);
  });

  it("links every family app absolutely from the origin", () => {
    expect(site.apps.length).toBe(5);
    for (const app of site.apps) {
      expect(app.href.startsWith(`${site.origin}/`)).toBe(true);
      expect(app.href.endsWith("/")).toBe(true);
    }
  });

  it("points at the opensheet app, repo and guides", () => {
    expect(site.loginUrl).toBe("https://opensheet.altalune.id/login");
    expect(site.githubUrl).toBe("https://github.com/altalune-id/opensheet");
    expect(site.skillUrl).toBe(
      "https://github.com/altalune-id/opensheet/tree/main/skills/opensheet-api",
    );
    expect(site.googleSetupUrl).toBe(
      "https://github.com/altalune-id/opensheet/blob/main/gworkspace/README.md#connecting-an-account",
    );
    expect(site.termsUrl).toBe("https://opensheet.altalune.id/terms");
    expect(site.privacyUrl).toBe("https://opensheet.altalune.id/privacy");
  });

  it("names the repo for the star count", () => {
    expect(site.githubRepo).toBe("altalune-id/opensheet");
    expect(site.githubUrl).toBe(`https://github.com/${site.githubRepo}`);
  });

  it("links the self-host resources", () => {
    expect(site.packageUrl).toBe(
      "https://github.com/altalune-id/opensheet/pkgs/container/opensheet",
    );
    expect(site.releasesUrl).toBe("https://github.com/altalune-id/opensheet/releases");
    expect(site.deployGuideUrl).toBe(
      "https://github.com/altalune-id/opensheet/blob/main/docs/deployment/opensheet.md",
    );
    expect(site.docsUrl).toBe("https://github.com/altalune-id/opensheet/blob/main/docs/README.md");
    expect(site.image).toBe("ghcr.io/altalune-id/opensheet");
    expect(site.hostedHost).toBe("opensheet.altalune.id");
    expect("setupGuideUrl" in site).toBe(false);
    expect("deployDocsUrl" in site).toBe(false);
  });

  it("self-host links point at this repo", () => {
    const urls = [site.packageUrl, site.releasesUrl, site.deployGuideUrl, site.docsUrl];
    for (const url of urls) expect(url.startsWith(`${site.githubUrl}/`), url).toBe(true);
    for (const url of [site.deployGuideUrl, site.docsUrl]) {
      const path = url.slice(`${site.githubUrl}/blob/main/`.length);
      expect(existsSync(resolve(import.meta.dirname, "../..", path)), path).toBe(true);
    }
  });

  it("shows no MCP url", () => {
    expect("mcpUrl" in site).toBe(false);
  });
});
