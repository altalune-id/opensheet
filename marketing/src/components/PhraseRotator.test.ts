import { enableAutoUnmount, mount } from "@vue/test-utils";
import { nextTick } from "vue";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";
import { FakeIntersectionObserver, installIntersectionObserver } from "../shared/testing/fakes";
import { setReducedMotion } from "../shared/composables/useReducedMotion";
import PhraseRotator from "./PhraseRotator.vue";

const phrases = ["one thing", "two things", "three things"];

enableAutoUnmount(afterEach);

function visible(wrapper: ReturnType<typeof mount>) {
  return wrapper
    .findAll("[data-phrase]")
    .filter((p) => !p.classes().includes("opacity-0"))
    .map((p) => p.text());
}

describe("PhraseRotator", () => {
  let restore: () => void;
  beforeEach(() => {
    vi.useFakeTimers();
    restore = installIntersectionObserver();
    setReducedMotion(false);
  });
  afterEach(() => {
    vi.useRealTimers();
    restore();
    localStorage.clear();
    delete document.documentElement.dataset.motion;
  });

  it("renders phrasing content only", () => {
    const wrapper = mount(PhraseRotator, { props: { phrases } });
    expect(wrapper.element.tagName).toBe("SPAN");
    expect(wrapper.find("ul, li, div, p, [aria-live]").exists()).toBe(false);
    expect(wrapper.find(".sr-only").text()).toBe("one thing");
    expect(
      wrapper
        .find('[aria-hidden="true"]')
        .findAll("[data-phrase]")
        .map((p) => p.text()),
    ).toEqual(phrases);
    expect(visible(wrapper)).toEqual(["one thing"]);
  });

  it("puts the highlight on the active text, not the sizing cell", () => {
    const wrapper = mount(PhraseRotator, { props: { phrases } });
    const active = wrapper
      .findAll("[data-phrase]")
      .find((p) => !p.classes().includes("opacity-0"))!;
    expect(active.classes()).not.toContain("rotator-mark");
    const mark = active.find(".rotator-mark.is-on");
    expect(mark.element.tagName).toBe("SPAN");
    expect(mark.text()).toBe("one thing");
    expect(wrapper.findAll(".rotator-mark.is-on")).toHaveLength(1);
  });

  it("wraps phrases, sizes each to its text and isolates the highlight", () => {
    const wrapper = mount(PhraseRotator, { props: { phrases } });
    expect(wrapper.classes()).toContain("isolate");
    expect(wrapper.find('[aria-hidden="true"]').classes()).toEqual(
      expect.arrayContaining(["inline-grid", "max-w-full"]),
    );
    for (const phrase of wrapper.findAll("[data-phrase]")) {
      expect(phrase.classes()).not.toContain("whitespace-nowrap");
      expect(phrase.classes()).toContain("justify-self-start");
    }
  });

  it("advances every interval while in view", async () => {
    const wrapper = mount(PhraseRotator, { props: { phrases, intervalMs: 1000 } });
    await nextTick();
    FakeIntersectionObserver.trigger(true);
    await nextTick();
    vi.advanceTimersByTime(1000);
    await nextTick();
    expect(visible(wrapper)).toEqual(["two things"]);
    vi.advanceTimersByTime(2000);
    await nextTick();
    expect(visible(wrapper)).toEqual(["one thing"]);
  });

  it("rotates every 2800ms by default", async () => {
    const wrapper = mount(PhraseRotator, { props: { phrases } });
    await nextTick();
    FakeIntersectionObserver.trigger(true);
    await nextTick();
    vi.advanceTimersByTime(2799);
    await nextTick();
    expect(visible(wrapper)).toEqual(["one thing"]);
    vi.advanceTimersByTime(1);
    await nextTick();
    expect(visible(wrapper)).toEqual(["two things"]);
  });

  it("fades and rises each phrase in, primary colored", async () => {
    const wrapper = mount(PhraseRotator, { props: { phrases } });
    const [active, next, prev] = wrapper.findAll("[data-phrase]");
    expect(active!.classes()).toEqual(expect.arrayContaining(["text-primary", "opacity-100"]));
    expect(next!.classes()).toEqual(expect.arrayContaining(["opacity-0", "translate-y-[0.3em]"]));
    expect(prev!.classes()).toEqual(expect.arrayContaining(["opacity-0", "-translate-y-[0.3em]"]));
  });

  it("starts no timer for one phrase", async () => {
    mount(PhraseRotator, { props: { phrases: ["only"] } });
    await nextTick();
    FakeIntersectionObserver.trigger(true);
    await nextTick();
    expect(vi.getTimerCount()).toBe(0);
  });

  it("stays on the first phrase with reduced motion", async () => {
    setReducedMotion(true);
    const wrapper = mount(PhraseRotator, { props: { phrases, intervalMs: 1000 } });
    await nextTick();
    FakeIntersectionObserver.trigger(true);
    await nextTick();
    vi.advanceTimersByTime(5000);
    await nextTick();
    expect(visible(wrapper)).toEqual(["one thing"]);
  });

  it("resets to the first phrase and leaves no timer when it leaves view mid-loop", async () => {
    const wrapper = mount(PhraseRotator, { props: { phrases, intervalMs: 1000 } });
    await nextTick();
    FakeIntersectionObserver.trigger(true);
    await nextTick();
    vi.advanceTimersByTime(1500);
    await nextTick();
    expect(visible(wrapper)).toEqual(["two things"]);
    FakeIntersectionObserver.trigger(false);
    await nextTick();
    expect(visible(wrapper)).toEqual(["one thing"]);
    expect(vi.getTimerCount()).toBe(0);
  });

  it("does not advance out of view", async () => {
    const wrapper = mount(PhraseRotator, { props: { phrases, intervalMs: 1000 } });
    await nextTick();
    vi.advanceTimersByTime(5000);
    await nextTick();
    expect(visible(wrapper)).toEqual(["one thing"]);
  });
});
