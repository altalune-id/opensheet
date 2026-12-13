import { mount, type VueWrapper } from "@vue/test-utils";
import { type Component, createSSRApp, defineComponent, h, nextTick } from "vue";
import { renderToString } from "vue/server-renderer";
import { afterEach, beforeEach, expect, it, vi } from "vite-plus/test";
import { setReducedMotion } from "../shared/composables/useReducedMotion";
import { FakeIntersectionObserver, installIntersectionObserver } from "../shared/testing/fakes";
import { hydrationWarnings } from "../shared/testing/hydrate";

export function timelineCases(opts: {
  component: Component;
  props: Record<string, unknown>;
  isFinal: (w: VueWrapper) => boolean;
  serverFinal: (html: string) => void;
  cues: { at: number; check: (w: VueWrapper) => boolean }[];
}) {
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

  async function start() {
    const w = mount(opts.component, { props: opts.props });
    await nextTick();
    FakeIntersectionObserver.trigger(true);
    await nextTick();
    return w;
  }

  it("hydrates without a mismatch", async () => {
    vi.useRealTimers();
    expect(await hydrationWarnings(opts.component, opts.props)).toEqual([]);
  });

  it("renders the final frame on the server", async () => {
    const html = await renderToString(
      createSSRApp({ render: () => h(opts.component, opts.props) }),
    );
    expect(html).not.toContain("is-live");
    opts.serverFinal(html);
  });

  it("fires the cues in order", async () => {
    const w = await start();
    expect(opts.isFinal(w)).toBe(true);
    let now = 0;
    for (const cue of opts.cues) {
      await vi.advanceTimersByTimeAsync(cue.at - now);
      now = cue.at;
      expect(cue.check(w), `cue at ${cue.at}`).toBe(true);
    }
    w.unmount();
  });

  it("shows the final frame with no timer when reduced motion turns on mid-loop", async () => {
    const w = await start();
    await vi.advanceTimersByTimeAsync(1000);
    setReducedMotion(true);
    await nextTick();
    expect(opts.isFinal(w)).toBe(true);
    expect(vi.getTimerCount()).toBe(0);
    w.unmount();
  });
}
