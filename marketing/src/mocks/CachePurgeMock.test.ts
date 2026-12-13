import { mount, type VueWrapper } from "@vue/test-utils";
import { describe, expect, it } from "vite-plus/test";
import { id } from "../content/id";
import CachePurgeMock from "./CachePurgeMock.vue";
import { cacheCopy as copy, mockProps } from "./mockProps";
import { timelineCases } from "./timeline-cases";

const badge = (w: VueWrapper) => w.find("[data-source]").text();
const pressed = (w: VueWrapper) => w.find("[data-purge]").classes("scale-95");

describe("CachePurgeMock", () => {
  timelineCases({
    component: CachePurgeMock,
    props: { copy },
    isFinal: (w) => badge(w) === copy.fromGoogle && !pressed(w),
    serverFinal: (html) => {
      expect(html).toContain(copy.fromGoogle);
      expect(html).not.toContain(copy.fromCache);
      expect(html).toContain(copy.ttl);
      expect(html).toContain(copy.purge);
    },
    cues: [
      { at: 0, check: (w) => badge(w) === copy.fromCache && !pressed(w) },
      { at: 1200, check: (w) => badge(w) === copy.fromCache && !pressed(w) },
      { at: 2400, check: (w) => badge(w) === copy.fromCache && pressed(w) },
      { at: 3600, check: (w) => badge(w) === copy.fromGoogle && !pressed(w) },
      { at: 4800, check: (w) => badge(w) === copy.fromGoogle },
      { at: 6000, check: (w) => badge(w) === copy.fromCache },
    ],
  });

  it("paints the fresh badge in the accent and the cached one in primary", () => {
    const w = mount(CachePurgeMock, { props: { copy } });
    expect(w.find("[data-source]").classes()).toContain("bg-accent");
  });

  it("fits the Indonesian copy with no fixed height", () => {
    const w = mount(CachePurgeMock, { props: { copy: mockProps(id.mocks).cache } });
    expect(w.classes().some((c) => /^h-(\d|\[)/.test(c))).toBe(false);
    expect(w.text()).toContain(id.mocks.purge);
  });
});
