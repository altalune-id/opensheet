import { mount, type VueWrapper } from "@vue/test-utils";
import { createSSRApp, defineComponent, h, nextTick } from "vue";
import { renderToString } from "vue/server-renderer";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";
import { id } from "../content/id";
import { setReducedMotion } from "../shared/composables/useReducedMotion";
import { FakeIntersectionObserver, installIntersectionObserver } from "../shared/testing/fakes";
import { hydrationWarnings } from "../shared/testing/hydrate";
import { rowObject } from "./demo";
import HeroFigure from "./HeroFigure.vue";
import { heroCopy as copy, mockProps } from "./mockProps";

const ring = (w: VueWrapper) => w.find(".sheet-row.is-selected").text();
const chip = (w: VueWrapper) => w.find("[data-scope]").classes("is-shown");
const json = (w: VueWrapper) => w.find("[data-json]").text();
const status = (w: VueWrapper) => w.find("[data-status]").classes("is-shown");
const request = (w: VueWrapper) => w.find("[data-request]").text();

function showsRow(w: VueWrapper, index: number) {
  const row = rowObject(index);
  return (
    ring(w).includes(row.id!) &&
    chip(w) &&
    json(w) === JSON.stringify(row, null, 2) &&
    status(w) &&
    request(w).endsWith(`/rows/${row.id}`)
  );
}

async function start() {
  const w = mount(HeroFigure, { props: { copy } });
  await nextTick();
  FakeIntersectionObserver.trigger(true);
  await nextTick();
  return w;
}

describe("HeroFigure", () => {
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
  });

  it("is one labeled picture with a hidden inside", () => {
    const w = mount(HeroFigure, { props: { copy } });
    expect(w.attributes("role")).toBe("img");
    expect(w.attributes("aria-label")).toBe(copy.alt);
    expect(w.element.firstElementChild!.getAttribute("aria-hidden")).toBe("true");
  });

  it("shows p-03 in full on the first frame", () => {
    expect(showsRow(mount(HeroFigure, { props: { copy } }), 2)).toBe(true);
  });

  it("renders the first frame on the server and hydrates without a mismatch", async () => {
    const html = await renderToString(createSSRApp({ render: () => h(HeroFigure, { copy }) }));
    expect(html).toContain("is-selected");
    expect(html).toContain("&quot;p-03&quot;");
    expect(html).not.toContain("is-live");
    vi.useRealTimers();
    expect(await hydrationWarnings(HeroFigure, { copy })).toEqual([]);
  });

  it("steps one phase every 1500ms and shows p-02 after one row period", async () => {
    const w = await start();
    await vi.advanceTimersByTimeAsync(1500);
    expect(ring(w)).toContain("p-02");
    expect(chip(w)).toBe(false);
    expect(json(w)).toContain('"p-03"');
    expect(status(w)).toBe(false);
    await vi.advanceTimersByTimeAsync(1500);
    expect(chip(w)).toBe(true);
    expect(request(w)).toContain("p-03");
    expect(json(w)).toContain('"p-03"');
    await vi.advanceTimersByTimeAsync(1500);
    expect(json(w)).toContain('"p-02"');
    expect(w.findAll("[data-json] .is-hl")).toHaveLength(4);
    expect(status(w)).toBe(false);
    await vi.advanceTimersByTimeAsync(1500);
    expect(showsRow(w, 1)).toBe(true);
    expect(w.find("[data-json] .is-hl").exists()).toBe(false);
    await vi.advanceTimersByTimeAsync(6000);
    expect(showsRow(w, 3)).toBe(true);
    await vi.advanceTimersByTimeAsync(6000);
    expect(showsRow(w, 2)).toBe(true);
    w.unmount();
  });

  it("names the same row in the request and the JSON at every cue", async () => {
    const w = await start();
    const jsonId = () => JSON.parse(json(w)).id;
    const urlId = () => w.find("[data-request] [data-full]").text().split("/").at(-1);
    expect(urlId()).toBe(jsonId());
    for (let t = 0; t < 12; t++) {
      await vi.advanceTimersByTimeAsync(1500);
      expect(urlId(), `cue ${t + 1}`).toBe(jsonId());
    }
    w.unmount();
  });

  it("freezes on the first frame under reduced motion", async () => {
    setReducedMotion(true);
    const w = await start();
    await vi.advanceTimersByTimeAsync(9000);
    expect(showsRow(w, 2)).toBe(true);
    expect(vi.getTimerCount()).toBe(0);
    w.unmount();
  });

  it("returns to the first frame when reduced motion turns on mid-loop", async () => {
    const w = await start();
    await vi.advanceTimersByTimeAsync(4500);
    setReducedMotion(true);
    await nextTick();
    expect(showsRow(w, 2)).toBe(true);
    expect(vi.getTimerCount()).toBe(0);
    w.unmount();
  });

  it("fits the Indonesian copy with no fixed height", () => {
    const w = mount(HeroFigure, { props: { copy: mockProps(id.mocks).hero } });
    expect(w.attributes("aria-label")).toBe(id.mocks.heroAlt);
    expect(w.classes().some((c) => /^h-(\d|\[)/.test(c))).toBe(false);
  });

  it("puts the sheet and the card side by side from 900px", () => {
    const grid = mount(HeroFigure, { props: { copy } }).find('[aria-hidden="true"]');
    expect(grid.classes()).toEqual(
      expect.arrayContaining([
        "grid",
        "gap-4",
        "min-[900px]:grid-cols-[minmax(0,1.2fr)_minmax(0,1fr)]",
      ]),
    );
  });
});
