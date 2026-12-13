import { mount, type VueWrapper } from "@vue/test-utils";
import { createSSRApp, defineComponent, h, nextTick } from "vue";
import { renderToString } from "vue/server-renderer";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";
import { id } from "../content/id";
import { rowObject } from "../mocks/demo";
import { playgroundProps as props, playgroundFor } from "../mocks/mockProps";
import { setReducedMotion } from "../shared/composables/useReducedMotion";
import { FakeIntersectionObserver, installIntersectionObserver } from "../shared/testing/fakes";
import { hydrationWarnings } from "../shared/testing/hydrate";
import QueryPlayground, { CHAR_MS, STEP_MS } from "./QueryPlayground.vue";

const presets = props.copy.presets;
const radios = (w: VueWrapper) => w.findAll('[role="radio"]');
const checked = (w: VueWrapper) =>
  radios(w).findIndex((b) => b.attributes("aria-checked") === "true");
const typing = (w: VueWrapper) => w.find(".is-typing").exists();
const json = (w: VueWrapper) => JSON.parse(w.find("[data-json]").text());
const rowsOf = (i: number) => presets[i]!.expected.map(rowObject);
const typedAt = (i: number) => i * STEP_MS + presets[i]!.query.length * CHAR_MS + 100;

async function start() {
  const w = mount(QueryPlayground, { props, attachTo: document.body });
  await nextTick();
  FakeIntersectionObserver.trigger(true);
  await nextTick();
  return w;
}

describe("QueryPlayground", () => {
  let restore: () => void;

  beforeEach(async () => {
    vi.useFakeTimers();
    mount(defineComponent({ setup: () => () => h("div") })).unmount();
    await vi.runAllTimersAsync();
    restore = installIntersectionObserver();
  });

  afterEach(() => {
    restore();
    setReducedMotion(false);
    localStorage.clear();
    delete document.documentElement.dataset.motion;
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  it("times the loop like the mock", () => {
    expect(STEP_MS).toBe(6000);
    expect(CHAR_MS).toBe(15);
  });

  it("hydrates without a mismatch", async () => {
    vi.useRealTimers();
    expect(await hydrationWarnings(QueryPlayground, props)).toEqual([]);
  });

  it("renders preset 1 in full on the server", async () => {
    const html = await renderToString(createSSRApp({ render: () => h(QueryPlayground, props) }));
    const div = document.createElement("div");
    div.innerHTML = html;
    const buttons = [...div.querySelectorAll('[role="radio"]')];
    expect(buttons.map((b) => b.getAttribute("aria-checked"))).toEqual(["true", "false", "false"]);
    expect(buttons.every((b) => b.getAttribute("type") === "button")).toBe(true);
    expect(div.textContent).toContain(presets[0]!.query);
    expect(div.textContent).toContain(props.copy.base);
    expect(div.textContent).toContain(props.copy.auth);
    expect(JSON.parse(div.querySelector("[data-json]")!.textContent!)).toEqual(rowsOf(0));
    expect(html).not.toContain("is-typing");
    expect(div.firstElementChild!.getAttribute("role")).toBe("group");
    expect(div.firstElementChild!.getAttribute("aria-label")).toBe(props.copy.alt);
  });

  it("offers the presets as a radio group", () => {
    const w = mount(QueryPlayground, { props });
    const group = w.find('[role="radiogroup"]');
    expect(group.attributes("aria-labelledby")).toBeTruthy();
    expect(w.find(`#${group.attributes("aria-labelledby")}`).text()).toBe(props.copy.presetLabel);
    expect(group.findAll('button[role="radio"]')).toHaveLength(3);
    expect(radios(w)[0]!.classes()).toContain("border-primary");
    expect(radios(w)[1]!.classes()).toContain("border-base-300");
  });

  it("uses one tab stop: the checked radio", async () => {
    const w = mount(QueryPlayground, { props });
    expect(radios(w).map((r) => r.attributes("tabindex"))).toEqual(["0", "-1", "-1"]);
    await radios(w)[2]!.trigger("click");
    expect(radios(w).map((r) => r.attributes("tabindex"))).toEqual(["-1", "-1", "0"]);
  });

  it.each([
    ["ArrowDown", 0, 1],
    ["ArrowRight", 0, 1],
    ["ArrowUp", 0, 2],
    ["ArrowLeft", 1, 0],
    ["ArrowDown", 2, 0],
    ["Home", 2, 0],
    ["End", 0, 2],
  ])("moves %s from %i to %i, checks, focuses and pins", async (key, from, to) => {
    const w = await start();
    if (from) await radios(w)[from]!.trigger("click");
    await radios(w)[from]!.trigger("keydown", { key });
    expect(checked(w)).toBe(to);
    expect(document.activeElement).toBe(radios(w)[to]!.element);
    expect(json(w)).toEqual(rowsOf(to));
    expect(vi.getTimerCount()).toBe(0);
    w.unmount();
  });

  it("lists all 11 operators and marks the one the preset uses", async () => {
    const w = mount(QueryPlayground, { props });
    const chips = w.findAll("[data-op]");
    expect(chips.map((c) => c.text())).toEqual(props.copy.operators);
    const active = () => w.findAll("[data-op].border-primary").map((c) => c.text());
    expect(active()).toEqual(["gt"]);
    await radios(w)[1]!.trigger("click");
    expect(active()).toEqual(["gte"]);
    await radios(w)[2]!.trigger("click");
    expect(active()).toEqual(["lt"]);
  });

  it("renders num. and date. in the note as code", () => {
    const w = mount(QueryPlayground, { props });
    const note = w.find("[data-note]");
    expect(note.text()).toBe(props.copy.note);
    expect(note.findAll("code").map((c) => c.text())).toEqual(["num.", "date."]);
  });

  it("types each query at CHAR_MS per character", async () => {
    const w = await start();
    await vi.advanceTimersByTimeAsync(0);
    expect(typing(w)).toBe(true);
    const line = w.find(".type-line");
    expect(line.attributes("style")).toContain(`--dur: ${presets[0]!.query.length * CHAR_MS}ms`);
    w.unmount();
  });

  it("advances every 6000ms, swaps the response once typed, and wraps", async () => {
    const w = await start();
    await vi.advanceTimersByTimeAsync(STEP_MS - 1);
    expect(checked(w)).toBe(0);
    await vi.advanceTimersByTimeAsync(1);
    expect(checked(w)).toBe(1);
    expect(typing(w)).toBe(true);
    expect(json(w)).toEqual(rowsOf(0));
    expect(w.find("[data-response]").classes()).toContain("opacity-55");
    await vi.advanceTimersByTimeAsync(typedAt(1) - STEP_MS);
    expect(typing(w)).toBe(false);
    expect(json(w)).toEqual(rowsOf(1));
    expect(w.find("[data-response]").classes()).not.toContain("opacity-55");
    await vi.advanceTimersByTimeAsync(3 * STEP_MS - typedAt(1));
    expect(checked(w)).toBe(0);
    w.unmount();
  });

  it("pins a clicked preset and stops for good", async () => {
    const w = await start();
    await vi.advanceTimersByTimeAsync(100);
    await radios(w)[2]!.trigger("click");
    await nextTick();
    expect(checked(w)).toBe(2);
    expect(typing(w)).toBe(false);
    expect(json(w)).toEqual(rowsOf(2));
    expect(vi.getTimerCount()).toBe(0);
    await vi.advanceTimersByTimeAsync(3 * STEP_MS);
    expect(checked(w)).toBe(2);
    w.unmount();
  });

  it("keeps the current preset in full when reduced motion turns on mid-loop", async () => {
    const w = await start();
    await vi.advanceTimersByTimeAsync(STEP_MS + 100);
    expect(checked(w)).toBe(1);
    setReducedMotion(true);
    await nextTick();
    expect(checked(w)).toBe(1);
    expect(typing(w)).toBe(false);
    expect(json(w)).toEqual(rowsOf(1));
    expect(vi.getTimerCount()).toBe(0);
    w.unmount();
  });

  it("makes no network call across a loop and clicks", async () => {
    const fetchSpy = vi.fn();
    vi.stubGlobal("fetch", fetchSpy);
    const open = vi.spyOn(XMLHttpRequest.prototype, "open");
    const w = await start();
    await vi.advanceTimersByTimeAsync(3 * STEP_MS);
    for (const button of radios(w)) await button.trigger("click");
    expect(fetchSpy).not.toHaveBeenCalled();
    expect(open).not.toHaveBeenCalled();
    vi.unstubAllGlobals();
    w.unmount();
  });

  it("keeps the request on fixed lines: short path below sm, query and auth scroll", () => {
    const w = mount(QueryPlayground, { props });
    const bar = w.find("[data-request-bar]");
    expect(bar.html()).not.toMatch(/break-all|break-words/);
    expect(bar.find("[data-short]").text()).toBe("…/sheets/products");
    expect(bar.find("[data-full]").text()).toBe(props.copy.base);
    const scroll = bar.find("[data-scroll]");
    expect(scroll.classes()).toEqual(
      expect.arrayContaining(["overflow-x-auto", "whitespace-nowrap"]),
    );
    expect(scroll.attributes("tabindex")).toBe("0");
    expect(scroll.text()).toContain(presets[0]!.query);
    expect(scroll.text()).toContain(props.copy.auth);
  });

  it("shows the Link line only for preset 2", async () => {
    const w = mount(QueryPlayground, { props });
    for (const [i, preset] of presets.entries()) {
      await radios(w)[i]!.trigger("click");
      expect(w.find("[data-extra]").exists()).toBe(i === 1);
      if (preset.link) expect(w.find("[data-extra]").text()).toBe(`Link: ${preset.link}`);
    }
  });

  it("fits the Indonesian copy with no fixed height", () => {
    const w = mount(QueryPlayground, { props: playgroundFor(id) });
    expect(w.findAll('[role="radio"]').map((r) => r.text())).toEqual(
      id.query.presets.map((p) => p.label),
    );
    expect(w.classes().some((c) => /^h-(\d|\[)/.test(c))).toBe(false);
    expect(w.html()).not.toMatch(/\bh-\[\d+rem\]/);
  });
});
