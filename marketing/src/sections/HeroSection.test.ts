import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vite-plus/test";
import { en } from "../content/en";
import { site } from "../site";
import HeroSection from "./HeroSection.vue";

describe("HeroSection", () => {
  const w = mount(HeroSection, { props: { copy: en.hero, mocks: en.mocks } });

  it("keeps the headline and the first phrase in the h1, the rest outside it", () => {
    const h1 = w.find("h1");
    expect(h1.text()).toContain(en.hero.headline);
    expect(h1.find(".sr-only").text()).toBe(en.hero.phrases[0]);
    const outside = w
      .findAll(".sr-only")
      .filter((el) => !h1.element.contains(el.element))
      .map((el) => el.text())
      .join(" ");
    for (const phrase of en.hero.phrases.slice(1)) expect(outside).toContain(phrase);
    expect(w.findAll("h1")).toHaveLength(1);
  });

  it("links the two CTAs and no GitHub", () => {
    const href = (label: string) =>
      w
        .findAll("a")
        .find((a) => a.text() === label)!
        .attributes("href");
    expect(href(en.hero.primaryCta)).toBe(site.loginUrl);
    expect(href(en.hero.secondaryCta)).toBe("#query");
    expect(w.find(`a[href="${site.githubUrl}"]`).exists()).toBe(false);
  });

  it("lists the three chips and the figure caption", () => {
    expect(w.findAll("#top ul li").map((li) => li.text())).toEqual(en.hero.chips);
    expect(w.find("[data-caption]").text()).toBe(en.hero.caption);
  });

  it("sits on the page background with no pull-up", () => {
    const section = w.find("#top");
    expect(section.classes()).not.toContain("-mt-20");
    expect(section.classes()).not.toContain("bg-base-200");
    expect(w.find("h1").classes()).not.toEqual(expect.arrayContaining(["lg:text-6xl"]));
  });

  it("lets the CTA pair wrap inside the page width", () => {
    const ctas = w.find(`a[href="${site.loginUrl}"]`).element.parentElement!;
    expect(ctas.classList).toContain("max-w-full");
    expect(ctas.classList).toContain("flex-wrap");
  });

  it("shows the hero picture", () => {
    expect(w.find('[role="img"]').attributes("aria-label")).toBe(en.mocks.heroAlt);
  });
});
