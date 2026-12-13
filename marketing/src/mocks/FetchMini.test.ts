import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vite-plus/test";
import { id } from "../content/id";
import FetchMini from "./FetchMini.vue";
import { fetchCopy, mockProps } from "./mockProps";

describe("FetchMini", () => {
  it("shows the GET, the 200 and the p-01 row as strings", () => {
    const w = mount(FetchMini, { props: { copy: fetchCopy } });
    expect(w.text()).toContain("GET");
    expect(w.text()).toContain("…/sheets/products");
    expect(w.find("[data-status]").text()).toBe("200");
    const line = w.find("[data-row]").text();
    expect(line).toContain('"id": "p-01"');
    expect(line).toContain('"name": "Canvas cap"');
    expect(line).not.toMatch(/: \d/);
  });

  it("is fully hidden and holds no picture role", () => {
    const w = mount(FetchMini, { props: { copy: fetchCopy } });
    expect(w.attributes("aria-hidden")).toBe("true");
    expect(w.find('[role="img"]').exists()).toBe(false);
    expect(w.attributes("role")).toBeUndefined();
  });

  it("dims the status until its step is active", async () => {
    const w = mount(FetchMini, { props: { copy: fetchCopy, active: false } });
    expect(w.find("[data-status]").classes()).toContain("opacity-55");
    await w.setProps({ active: true });
    expect(w.find("[data-status]").classes()).not.toContain("opacity-55");
  });

  it("fits the Indonesian copy with no fixed height", () => {
    const w = mount(FetchMini, { props: { copy: mockProps(id.mocks).fetch } });
    expect(w.classes().some((c) => /^h-(\d|\[)/.test(c))).toBe(false);
  });
});
