import { createHead } from "@unhead/vue/client";
import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vite-plus/test";
import { copy } from "../content";
import { site } from "../site";
import HomePage from "./HomePage.vue";

const order = [
  "top",
  "how-it-works",
  "query",
  "writes",
  "control",
  "trust",
  "open-source",
  "pricing",
  "faq",
  "get-started",
];

function pmStrings(locale: "en" | "id"): string[] {
  const c = copy[locale];
  return [
    c.nav.cta,
    c.hero.headline,
    ...c.hero.phrases,
    c.hero.sub,
    c.hero.primaryCta,
    c.hero.secondaryCta,
    c.plugIn.title,
    ...c.plugIn.steps.flatMap((s) => [s.title, s.body]),
    ...[c.query, c.writes, c.keys, c.caching, c.trust, c.openSource].flatMap((s) => [
      s.title,
      s.body,
    ]),
    ...c.query.operators,
    c.openSource.self.deployLabel,
    c.openSource.cloud.title,
    c.openSource.self.title,
    c.openSource.self.docker,
    c.openSource.self.binary,
    c.openSource.self.db,
    c.pricing.body,
    ...c.faq.items.map((item) => item.q),
    ...c.faq.items.slice(0, 6).map((item) => item.a),
    c.finalCta.title,
    c.finalCta.cta,
  ];
}

describe.each(["en", "id"] as const)("HomePage %s", (locale) => {
  const c = copy[locale];
  const w = mount(HomePage, { props: { locale }, global: { plugins: [createHead()] } });

  it("starts with a skip link to a focusable main", () => {
    const first = w.find("a, button, summary, [tabindex]:not([tabindex='-1'])");
    expect(first.attributes("href")).toBe("#main");
    expect(first.text()).toBe(c.nav.skipLabel);
    expect(first.classes()).toEqual(expect.arrayContaining(["sr-only", "focus:not-sr-only"]));
    const main = w.find("main");
    expect(main.attributes("id")).toBe("main");
    expect(main.attributes("tabindex")).toBe("-1");
  });

  it("orders the sections as planned", () => {
    expect(w.findAll("main > section[id]").map((s) => s.attributes("id"))).toEqual(order);
  });

  it("has exactly one h1", () => {
    expect(w.findAll("h1")).toHaveLength(1);
  });

  it("links the open-source section to the repo, the guides and the hosted app", () => {
    const section = w.find("#open-source");
    const hrefs = new Set(section.findAll("a").map((a) => a.attributes("href")));
    expect(hrefs).toEqual(
      new Set([
        site.githubUrl,
        site.loginUrl,
        site.packageUrl,
        site.releasesUrl,
        site.deployGuideUrl,
        site.googleSetupUrl,
        site.docsUrl,
        site.skillUrl,
      ]),
    );
    const link = (href: string) => section.find(`a[href="${href}"]`).text();
    expect(link(site.packageUrl)).toContain(c.openSource.self.docker);
    expect(link(site.packageUrl)).toContain(site.image);
    expect(link(site.releasesUrl)).toContain(c.openSource.self.binary);
    expect(link(site.releasesUrl)).toContain(c.openSource.self.binaryLink);
    expect(link(site.deployGuideUrl)).toContain(c.openSource.self.deployLabel);
    expect(link(site.googleSetupUrl)).toContain(c.openSource.self.googleLinkLabel);
    expect(link(site.docsUrl)).toContain(c.openSource.self.docsLabel);
    expect(link(site.loginUrl)).toBe(c.openSource.cloud.cta);
    expect(section.text()).toContain(site.hostedHost);
    for (const point of c.openSource.cloud.points) expect(section.text()).toContain(point);
    expect(section.text()).toContain(c.openSource.license);
    expect(section.find("pre, code.block").exists()).toBe(false);
  });

  it("gives the nav CTA and the hero primary CTA the same variant and size", () => {
    const classes = w
      .findAll(`a[href="${site.loginUrl}"]`)
      .filter(
        (a) =>
          (a.text() === c.nav.cta && !a.element.closest("main")) ||
          (a.text() === c.hero.primaryCta && !!a.element.closest("#top")),
      )
      .map((a) =>
        a
          .classes()
          .filter((k) => k.startsWith("btn"))
          .sort()
          .join(" "),
      );
    expect(classes.length).toBeGreaterThanOrEqual(2);
    expect(new Set(classes).size).toBe(1);
  });

  it("puts a pause button on every looping stage, outside the pictures", () => {
    for (const id of ["top", "how-it-works", "query", "writes", "caching"]) {
      const buttons = w.findAll(`#${id} button[aria-label="${c.nav.pauseLabel}"]`);
      expect(buttons, id).toHaveLength(1);
      expect(buttons[0]!.element.closest('[role="img"]'), id).toBeNull();
    }
    expect(w.find('[role="img"] button').exists()).toBe(false);
  });

  it("puts 4 links in the nav, writes among them, and a primary CTA", () => {
    expect(c.nav.links.map((l) => l.href)).toEqual(["#how-it-works", "#query", "#writes", "#faq"]);
    const nav = w.find("header");
    for (const l of c.nav.links)
      expect(nav.find(`a[href="${l.href}"]`).exists(), l.href).toBe(true);
    const cta = nav.findAll(`a[href="${site.loginUrl}"]`).at(-1)!;
    expect(cta.classes()).toEqual(expect.arrayContaining(["btn", "btn-primary"]));
  });

  it("draws your data on the dark theme with the two Google scopes", () => {
    const trust = w.find("#trust");
    expect(trust.attributes("data-theme")).toBe("site-dark");
    expect(trust.findAll("[data-scope-chip]").map((x) => x.text())).toEqual([
      "drive.file",
      "email",
    ]);
  });

  it("names the pricing band by its tag", () => {
    const band = w.find("#pricing");
    expect(band.element.tagName).toBe("SECTION");
    expect(band.attributes("aria-label")).toBe(c.pricing.tag);
    expect(band.text()).toContain(c.pricing.body);
  });

  it("opens the first FAQ answer and links the last one to the repo", () => {
    const details = w.findAll("#faq details");
    expect(details[0]!.attributes("open")).toBeDefined();
    expect(details[1]!.attributes("open")).toBeUndefined();
    expect(details[6]!.find(`a[href="${site.githubUrl}"]`).text()).toBe(
      "github.com/altalune-id/opensheet",
    );
    expect(details[6]!.text()).toContain(c.faq.items[6]!.a);
  });

  it("puts the pricing line under the final CTA", () => {
    const final = w.find("#get-started");
    expect(final.find(`a[href="${site.loginUrl}"]`).text()).toBe(c.finalCta.cta);
    expect(final.text()).toContain(c.pricing.body);
  });

  it("links GitHub and both locales from the nav", () => {
    const nav = w.find("nav, header");
    expect(nav.find(`a[href="${site.githubUrl}"]`).exists()).toBe(true);
    for (const page of site.pages)
      expect(nav.html()).toContain(`href="${site.base + page.path.slice(1)}"`);
  });

  it("links the opensheet-api skill from one developer line", () => {
    const link = w.find(`#open-source a[href="${site.skillUrl}"]`);
    expect(link.text()).toBe(c.openSource.self.skillLink);
    expect(link.element.closest("p")!.textContent!.replace(/\s+/g, " ").trim()).toBe(
      c.openSource.self.skillLine,
    );
    expect(w.findAll(`a[href="${site.skillUrl}"]`)).toHaveLength(1);
  });

  it("has no works-with strip", () => {
    expect(w.find("#works-with").exists()).toBe(false);
    expect(w.find(".marquee").exists()).toBe(false);
  });

  it("draws no decorative pattern or empty chrome", () => {
    expect(w.html()).not.toMatch(/sheet-grid|mockup-browser-toolbar|skeleton/);
  });

  it("links the FAQ answer to the repo", () => {
    expect(w.find(`#faq a[href="${site.githubUrl}"]`).exists()).toBe(true);
  });

  it("renders every pm string verbatim", () => {
    const text = w.text().replace(/\s+/g, " ");
    for (const s of pmStrings(locale)) expect(text, s).toContain(s);
  });

  it("has no copy bar and no MCP link", () => {
    expect(w.find("input[readonly]").exists()).toBe(false);
    expect(w.html()).not.toContain("/mcp");
  });

  it("links the footer apps to site.apps", () => {
    const hrefs = w
      .find("footer")
      .findAll("a")
      .map((a) => a.attributes("href"));
    for (const app of site.apps) expect(hrefs).toContain(app.href);
  });

  it("passes the menu label to the nav", () => {
    expect(w.html()).toContain(c.nav.menuLabel);
  });
});
