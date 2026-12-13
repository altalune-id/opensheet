import { mount, type VueWrapper } from "@vue/test-utils";
import { describe, expect, it } from "vite-plus/test";
import CachePurgeMock from "./CachePurgeMock.vue";
import { id } from "../content/id";
import { columns, rowObject, rows } from "./demo";
import DriveScopeCard from "./DriveScopeCard.vue";
import JsonCard from "./JsonCard.vue";
import KeyChip from "./KeyChip.vue";
import KeyForm from "./KeyForm.vue";
import PickerMini from "./PickerMini.vue";
import PublishCard from "./PublishCard.vue";
import {
  cacheCopy,
  driveCopy,
  fetchCopy,
  heroCopy,
  keyProps,
  mockProps,
  pickerCopy,
  publishCopy,
  writeProps,
} from "./mockProps";
import SheetGrid from "./SheetGrid.vue";
import HeroFigure from "./HeroFigure.vue";
import FetchMini from "./FetchMini.vue";
import WriteRowMock from "./WriteRowMock.vue";

const interactive = "button, a, input, select, textarea, [tabindex]";

const pictures = (): [VueWrapper, string][] => [
  [mount(HeroFigure, { props: { copy: heroCopy } }), heroCopy.alt],
  [mount(WriteRowMock, { props: writeProps }), writeProps.copy.alt],
  [mount(KeyForm, { props: keyProps }), keyProps.copy.alt],
  [mount(CachePurgeMock, { props: { copy: cacheCopy } }), cacheCopy.alt],
  [mount(DriveScopeCard, { props: { copy: driveCopy } }), driveCopy.alt],
];

const steps = (): VueWrapper[] => [
  mount(PickerMini, { props: { copy: pickerCopy } }),
  mount(PublishCard, { props: { copy: publishCopy } }),
  mount(FetchMini, { props: { copy: fetchCopy } }),
];

const all = (): VueWrapper[] => [
  mount(SheetGrid, { props: { columns, rows, selected: 2 } }),
  mount(SheetGrid, { props: { columns, rows, matched: [1], compact: true } }),
  mount(JsonCard, {
    props: { request: "GET /x", body: rowObject(2), status: "200", prefix: "osk_", scopes: [] },
  }),
  mount(KeyChip, { props: { prefix: "osk_", scopes: ["sheets:read"] } }),
  ...pictures().map(([w]) => w),
  ...steps(),
];

describe("mocks", () => {
  it("hold no interactive element and no heading", () => {
    for (const w of all()) {
      expect(w.find(interactive).exists(), w.html()).toBe(false);
      expect(w.find("h1, h2, h3, h4, h5, h6").exists(), w.html()).toBe(false);
    }
  });

  it("label each picture and hide its inside", () => {
    for (const [w, alt] of pictures()) {
      expect(w.attributes("role")).toBe("img");
      expect(alt.length).toBeGreaterThan(0);
      expect(w.attributes("aria-label")).toBe(alt);
      expect(w.element.firstElementChild?.getAttribute("aria-hidden")).toBe("true");
    }
  });

  it("hide the step visuals", () => {
    for (const w of steps()) expect(w.attributes("aria-hidden")).toBe("true");
  });

  it("fit the Indonesian drive card with no fixed height", () => {
    const w = mount(DriveScopeCard, { props: { copy: mockProps(id.mocks).drive } });
    expect(w.classes().some((c) => /^h-(\d|\[)/.test(c))).toBe(false);
    expect(w.text()).toContain(id.mocks.access);
    expect(w.html()).not.toMatch(/\btruncate\b|[\s"]h-\[52px\]/);
  });

  it("show one picked file in the drive card", () => {
    const w = mount(DriveScopeCard, { props: { copy: driveCopy } });
    expect(w.findAll('[aria-checked="true"]')).toHaveLength(1);
    expect(w.text()).toContain(driveCopy.access);
  });

  it("check only the read scope on the key form", () => {
    const w = mount(KeyForm, { props: keyProps });
    expect(w.findAll('[aria-checked="true"]')).toHaveLength(1);
    expect(w.text()).toContain("osk_");
    expect(w.text()).toContain(keyProps.copy.shownOnce);
  });
});
