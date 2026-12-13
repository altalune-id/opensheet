import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vite-plus/test";
import { rowObject } from "./demo";
import JsonCard from "./JsonCard.vue";

const base = {
  request: "GET …/sheets/products/rows/p-03",
  body: rowObject(2),
  status: "200",
  prefix: "osk_",
  scopes: ["sheets:read"],
};

describe("JsonCard", () => {
  it("renders the body exactly as pretty JSON, one line each", () => {
    const w = mount(JsonCard, { props: base });
    expect(w.find("[data-json]").text()).toBe(JSON.stringify(base.body, null, 2));
    expect(w.findAll("[data-json] .json-line")).toHaveLength(6);
  });

  it("splits the request line into method and path, status on the right", () => {
    const w = mount(JsonCard, { props: base });
    const head = w.find("[data-head]");
    expect(head.classes()).toEqual(expect.arrayContaining(["h-11", "px-3.5", "gap-2.5"]));
    expect(head.find("[data-method]").text()).toBe("GET");
    expect(w.find("[data-request] [data-full]").text()).toBe("…/sheets/products/rows/p-03");
    expect(head.find("[data-status]").text()).toBe("200");
  });

  it("shows the key line under the request: bearer, key prefix and scope", () => {
    const w = mount(JsonCard, { props: base });
    const auth = w.find("[data-auth]");
    expect(auth.text()).toMatch(/^Authorization: Bearer\s*osk_••••\s*sheets:read$/);
  });

  it("hides the status and scope until shown, highlights only the asked lines", async () => {
    const w = mount(JsonCard, { props: { ...base, statusShown: false, scopeShown: false } });
    expect(w.find("[data-status]").classes()).not.toContain("is-shown");
    expect(w.find("[data-scope]").classes()).not.toContain("is-shown");
    expect(w.find(".is-hl").exists()).toBe(false);
    await w.setProps({ statusShown: true, scopeShown: true, highlight: true });
    expect(w.find("[data-status]").classes()).toContain("is-shown");
    expect(w.findAll(".json-line.is-hl")).toHaveLength(4);
  });

  it("uses no v-html", () => {
    const w = mount(JsonCard, { props: { ...base, body: { a: "<b>x</b>" } } });
    expect(w.find("b").exists()).toBe(false);
    expect(w.text()).toContain("<b>x</b>");
  });
});
