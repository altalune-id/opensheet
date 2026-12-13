// @vitest-environment node
import { createSSRApp, h, type Component } from "vue";
import { renderToString } from "vue/server-renderer";
import { describe, expect, it } from "vite-plus/test";
import PlugInStory from "./PlugInStory.vue";
import SpotlightLoop from "./SpotlightLoop.vue";
import FaqList from "./FaqList.vue";
import PhraseRotator from "./PhraseRotator.vue";

async function render(
  component: Component,
  props: Record<string, unknown> = {},
  slots: Record<string, () => unknown> = {},
) {
  return renderToString(createSSRApp({ render: () => h(component, props, slots) }));
}

describe("page components render on the server", () => {
  it("PhraseRotator renders on the server, no data-inview", async () => {
    const html = await render(PhraseRotator, { phrases: ["a", "b"] });
    expect(html).toContain('<span class="sr-only">a</span>');
    expect(html).not.toContain("data-inview");
  });

  it("SpotlightLoop renders on the server", async () => {
    const html = await render(SpotlightLoop, { count: 2 }, { default: () => h("i", "slot") });
    expect(html).toContain("slot");
    expect(html).not.toContain("data-inview");
  });

  it("PlugInStory renders on the server", async () => {
    const steps = [1, 2, 3].map((n) => ({ title: `t${n}`, body: `b${n}` }));
    const html = await render(PlugInStory, { steps });
    expect(html).toContain("b3");
    expect(html).not.toContain("data-inview");
  });

  it("FaqList renders on the server", async () => {
    const faq = await render(FaqList, { items: [{ q: "Q", a: "A" }] });
    expect(faq).not.toContain("data-inview");
    expect(faq).toContain("<details");
  });
});
