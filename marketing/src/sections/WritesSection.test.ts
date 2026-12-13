import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vite-plus/test";
import { en } from "../content/en";
import WritesSection from "./WritesSection.vue";

describe("WritesSection", () => {
  const w = mount(WritesSection, { props: { copy: en.writes, mocks: en.mocks } });

  it("puts the deletes line right under the body", () => {
    const texts = w.findAll("p").map((p) => p.text());
    expect(texts.indexOf(en.writes.deletes)).toBe(texts.indexOf(en.writes.body) + 1);
  });

  it("uses no FeatureBlock and keeps two columns from 440px each", () => {
    expect(w.find("#writes > div").classes()).toContain(
      "grid-cols-[repeat(auto-fit,minmax(min(100%,440px),1fr))]",
    );
  });
});
