import { mount, type VueWrapper } from "@vue/test-utils";
import { describe, expect, it } from "vite-plus/test";
import { id } from "../content/id";
import { mockProps, writeProps as props } from "./mockProps";
import { timelineCases } from "./timeline-cases";
import WriteRowMock from "./WriteRowMock.vue";

const values = (w: VueWrapper) => w.findAll("[data-field]").map((f) => f.text().trim());
const focused = (w: VueWrapper) =>
  w.findAll("[data-field]").findIndex((f) => f.classes("border-primary"));
const inserted = (w: VueWrapper) => w.find(".new-row").classes("is-inserted");
const status = (w: VueWrapper) => w.find("[data-status]").classes("is-shown");
const pressed = (w: VueWrapper) => w.find("[data-submit]").classes("scale-96");
const filled = (n: number) => (w: VueWrapper) =>
  values(w).filter(Boolean).length === n && (n === 0 || focused(w) === n - 1);
const full = props.copy.fields.map((f) => f.value);

describe("WriteRowMock", () => {
  timelineCases({
    component: WriteRowMock,
    props,
    isFinal: (w) =>
      values(w).join() === full.join() &&
      focused(w) === -1 &&
      inserted(w) &&
      status(w) &&
      !pressed(w),
    serverFinal: (html) => {
      expect(html).toContain("is-inserted");
      expect(html).toContain("Bucket hat");
      expect(html).toContain("7f3c…");
      expect(html).toMatch(/data-status[^>]*is-shown|is-shown[^>]*data-status/);
    },
    cues: [
      { at: 0, check: (w) => filled(0)(w) && !inserted(w) && !status(w) },
      { at: 700, check: filled(1) },
      { at: 1400, check: filled(2) },
      { at: 2100, check: filled(3) },
      { at: 2800, check: (w) => filled(4)(w) && !pressed(w) },
      { at: 3500, check: (w) => pressed(w) && focused(w) === -1 && !inserted(w) },
      { at: 4200, check: (w) => inserted(w) && !pressed(w) && !status(w) },
      { at: 4900, check: (w) => status(w) },
      { at: 8400, check: (w) => filled(0)(w) && !inserted(w) },
    ],
  });

  it("has no fixed height and fits the Indonesian copy", () => {
    const w = mount(WriteRowMock, { props: mockProps(id.mocks).write });
    expect(w.html()).not.toContain("h-[38rem]");
    expect(w.classes().some((c) => /^h-(\d|\[)/.test(c))).toBe(false);
    expect(w.text()).toContain(id.mocks.submit);
    expect(w.text()).toContain(id.mocks.writable);
  });

  it("puts the form beside the request and grid once the figure is 500px wide", () => {
    const grid = mount(WriteRowMock, { props }).find('[aria-hidden="true"]');
    expect(grid.classes()).toEqual(
      expect.arrayContaining(["gap-3", "@min-[500px]:grid-cols-[minmax(0,5fr)_minmax(0,7fr)]"]),
    );
  });

  it("shows the short POST path and the idempotency key", () => {
    const w = mount(WriteRowMock, { props });
    expect(w.find("[data-request]").text()).toBe("…/products/rows");
    expect(w.text()).toContain("Idempotency-Key:");
  });
});
