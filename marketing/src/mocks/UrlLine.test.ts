import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vite-plus/test";
import { urlChip, writeBody } from "./demo";
import JsonCard from "./JsonCard.vue";
import UrlLine, { shortUrl } from "./UrlLine.vue";

function oneLine(el: ReturnType<typeof mount>["element"] | Element) {
  const root = el as HTMLElement;
  expect(root.className).toMatch(/\bwhitespace-nowrap\b/);
  expect(root.className).toMatch(/\boverflow-hidden\b/);
  expect(root.className).toMatch(/\bh-\d/);
  expect(root.outerHTML).not.toMatch(/break-all|break-words|whitespace-pre-wrap/);
  const full = root.querySelector("[data-full]")!;
  const short = root.querySelector("[data-short]")!;
  expect(full.className).toMatch(/\bhidden\b/);
  expect(full.className).toMatch(/\bsm:inline\b/);
  expect(full.className).toMatch(/\btruncate\b/);
  expect(short.className).toMatch(/\bsm:hidden\b/);
  expect(short.className).toMatch(/\btruncate\b/);
}

describe("UrlLine", () => {
  it("shortens a URL to its last two path segments", () => {
    expect(shortUrl(urlChip)).toBe("…/sheets/products");
    expect(shortUrl("POST /api/v1/orgs/acme/projects/shop/sheets/products/rows")).toBe(
      "POST …/products/rows",
    );
    expect(shortUrl("GET …/sheets/products/rows/p-03")).toBe("GET …/rows/p-03");
    expect(shortUrl("/a")).toBe("/a");
  });

  it("renders one line: short below sm, truncated full from sm", () => {
    const w = mount(UrlLine, { props: { url: urlChip } });
    oneLine(w.element);
    expect(w.find("[data-full]").text()).toBe(urlChip);
    expect(w.find("[data-short]").text()).toBe("…/sheets/products");
  });

  it("is what the hero request line uses", () => {
    const card = mount(JsonCard, {
      props: {
        request: "GET …/sheets/products/rows/p-03",
        body: writeBody,
        status: "200",
        prefix: "osk_",
        scopes: ["sheets:read"],
      },
    });
    oneLine(card.find("[data-request] [data-url-line]").element);
    expect(card.find("[data-request] [data-short]").text()).toBe("…/rows/p-03");
  });
});
