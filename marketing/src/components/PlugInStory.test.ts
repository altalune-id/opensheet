import { mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it } from "vite-plus/test";
import { id } from "../content/id";
import { mockProps } from "../mocks/mockProps";
import PlugInSection from "../sections/PlugInSection.vue";
import { setReducedMotion } from "../shared/composables/useReducedMotion";
import { installIntersectionObserver } from "../shared/testing/fakes";
import PlugInStory from "./PlugInStory.vue";

const steps = [
  { title: "Connect", body: "Pick the spreadsheet." },
  { title: "Publish", body: "Name the tab." },
  { title: "Fetch", body: "Call the URL." },
];

describe("PlugInStory", () => {
  let restore: () => void;
  beforeEach(() => {
    restore = installIntersectionObserver();
    setReducedMotion(false);
  });
  afterEach(() => {
    restore();
    localStorage.clear();
  });

  it("renders an ordered list of three numbered cards, no typed line", () => {
    const wrapper = mount(PlugInStory, {
      props: { steps },
      slots: { "step-visual-2": "<b>visual two</b>" },
    });
    expect(wrapper.element.tagName).toBe("OL");
    const cards = wrapper.findAll("li[data-step]");
    expect(cards).toHaveLength(3);
    expect(cards.map((c) => c.find("[data-num]").text())).toEqual(["01", "02", "03"]);
    steps.forEach((step, i) => {
      expect(cards[i]!.find("h3").text()).toBe(step.title);
      expect(cards[i]!.text()).toContain(step.body);
    });
    expect(wrapper.find("[data-typed]").exists()).toBe(false);
    expect(cards[1]!.find("b").text()).toBe("visual two");
  });

  it("accepts exactly three steps", () => {
    const validator = (
      PlugInStory as unknown as { props: { steps: { validator: (v: unknown[]) => boolean } } }
    ).props.steps.validator;
    expect(validator(steps)).toBe(true);
    expect(validator(steps.slice(0, 2))).toBe(false);
    expect(validator([...steps, steps[0]])).toBe(false);
  });

  it("marks the active card with a primary border, shadow and number", () => {
    const wrapper = mount(PlugInStory, { props: { steps } });
    const [active, inactive] = wrapper.findAll("[data-step]");
    expect(active!.classes()).toEqual(expect.arrayContaining(["border-primary", "shadow-card"]));
    expect(active!.find("[data-num]").classes()).toContain("text-primary");
    expect(inactive!.classes()).toContain("border-base-300");
    expect(inactive!.classes()).not.toContain("border-primary");
    expect(inactive!.find("[data-num]").classes()).toContain("text-muted");
  });

  it("lays the steps in one column on a phone, three from 300px each", () => {
    const grid = mount(PlugInStory, { props: { steps } }).element;
    expect(grid.classList).toContain("grid-cols-[repeat(auto-fit,minmax(min(100%,300px),1fr))]");
    expect(grid.classList).toContain("gap-4");
  });

  it("uses FetchMini for step 3, hidden with no picture role, and no fixed heights in ID", () => {
    const w = mount(PlugInSection, { props: { copy: id.plugIn, mocks: id.mocks } });
    const cards = w.findAll("[data-step]");
    const third = cards[2]!.find("[data-fetch]");
    expect(third.exists()).toBe(true);
    expect(third.attributes("aria-hidden")).toBe("true");
    expect(w.find('[role="img"]').exists()).toBe(false);
    expect(third.text()).toContain(mockProps(id.mocks).fetch.status);
    for (const card of cards) {
      const visual = card.find('[aria-hidden="true"]');
      expect(visual.classes().some((c) => /^h-(\d|\[)/.test(c))).toBe(false);
      expect(visual.classes()).toContain("mt-auto");
    }
  });
});
