import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vite-plus/test";
import { en } from "../content/en";
import { id } from "../content/id";
import KeyForm from "../mocks/KeyForm.vue";
import { mockProps } from "../mocks/mockProps";
import ControlSection from "./ControlSection.vue";

describe("ControlSection", () => {
  const w = mount(ControlSection, {
    props: { keys: en.keys, caching: en.caching, mocks: en.mocks },
  });

  it("is section#control with the keys column before the caching column", () => {
    expect(w.element.tagName).toBe("SECTION");
    expect(w.attributes("id")).toBe("control");
    const ids = w.findAll("[id]").map((el) => el.attributes("id"));
    expect(ids.filter((x) => x === "keys" || x === "caching")).toEqual(["keys", "caching"]);
  });

  it("uses the smaller display size for both titles", () => {
    const titles = w.findAll("h2");
    expect(titles.map((h) => h.text())).toEqual([en.keys.title, en.caching.title]);
    for (const h of titles) expect(h.classes()).toContain("text-display-3");
  });

  it("keeps the shown-once label off the brand amber, which misses 4.5:1 on light", () => {
    const label = w.findAll("#keys span").find((s) => s.text() === en.mocks.shownOnce);
    expect(label?.classes()).toContain("text-base-content");
    expect(label?.classes().join(" ")).not.toContain("--brand");
  });

  it("shows three scopes with only sheets:read checked", () => {
    const scopes = w.findAll("#keys [data-scope]");
    expect(scopes.map((s) => s.text())).toEqual(["sheets:read", "sheets:write", "cache:purge"]);
    expect(w.findAll('#keys [aria-checked="true"]')).toHaveLength(1);
    expect(scopes[0]!.find('[aria-checked="true"]').exists()).toBe(true);
  });

  it("fits the Indonesian key form with no fixed height", () => {
    const form = mount(KeyForm, { props: mockProps(id.mocks).key });
    expect(form.classes().some((c) => /^h-(\d|\[)/.test(c))).toBe(false);
    expect(form.text()).toContain(id.mocks.shownOnce);
    expect(form.text()).toContain(id.mocks.keyExpires);
  });
});
