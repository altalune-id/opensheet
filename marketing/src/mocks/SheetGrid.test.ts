import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vite-plus/test";
import { columns, newRow, rows } from "./demo";
import SheetGrid from "./SheetGrid.vue";

const grid = (props: Record<string, unknown> = {}) =>
  mount(SheetGrid, { props: { columns, rows, ...props } });

describe("SheetGrid", () => {
  it("labels columns with letters and rows with numbers, header first", () => {
    const w = grid();
    expect(w.findAll("[data-letter]").map((el) => el.text())).toEqual(["A", "B", "C", "D"]);
    expect(w.findAll("[data-rownum]").map((el) => el.text())).toEqual([
      "1",
      "2",
      "3",
      "4",
      "5",
      "6",
    ]);
    expect(w.find("[data-header]").text()).toContain("price");
    expect(w.findAll(".sheet-row")[2]!.text()).toContain("Tote bag");
  });

  it.each([
    ["lg", "h-9", "h-9"],
    ["md", "h-[34px]", "h-[34px]"],
  ])("draws the %s size with a 26px letter row", (size, header, row) => {
    const w = grid({ size });
    expect(w.find("[data-letters]").classes()).toContain("h-[26px]");
    expect(w.find("[data-header]").classes()).toEqual(
      expect.arrayContaining([header, "font-semibold"]),
    );
    expect(w.find(".sheet-row").classes()).toContain(row);
  });

  it("draws the small size with no letter row and 30px rows", () => {
    const w = grid({ size: "sm" });
    expect(w.find("[data-letters]").exists()).toBe(false);
    expect(w.find("[data-header]").classes()).toContain("h-[30px]");
    expect(w.find("[data-header]").classes()).not.toContain("font-semibold");
  });

  it("marks the selected row", () => {
    const w = grid({ selected: 2 });
    const marked = w.findAll(".sheet-row.is-selected");
    expect(marked).toHaveLength(1);
    expect(marked[0]!.text()).toContain("p-03");
  });

  it("marks matched rows and mutes the rest", () => {
    const w = grid({ matched: [2, 4] });
    const sheetRows = w.findAll(".sheet-row");
    expect(sheetRows.map((r) => r.classes("is-match"))).toEqual([false, false, true, false, true]);
    for (const row of sheetRows) expect(row.classes()).toContain("playground-row");
  });

  it("leaves rows unmuted without a match set", () => {
    expect(grid().find(".playground-row").exists()).toBe(false);
  });

  it("adds a pending row that shows once inserted", async () => {
    const w = grid({ size: "sm", newRow: ["p-06", "Bucket hat", "110000", "8"], inserted: false });
    expect(w.find(".new-row").classes()).not.toContain("is-inserted");
    expect(w.findAll("[data-rownum]").at(-1)!.text()).toBe("7");
    await w.setProps({ inserted: true });
    expect(w.find(".new-row").classes()).toContain("is-inserted");
  });

  it.each([
    ["lg", 13, 10, 1],
    ["md", 13, 10, 1],
    ["sm", 12, 8, 0],
  ] as const)(
    "gives every %s column a minimum that fits its widest header or value",
    (size, font, pad, border) => {
      const w = grid({ size, newRow: [...newRow] });
      const mins = [...w.attributes("style")!.matchAll(/minmax\((\d+)px/g)].map((m) =>
        Number(m[1]),
      );
      expect(mins).toHaveLength(columns.length);
      columns.forEach((column, i) => {
        const widest = Math.max(column.length, ...[...rows, newRow].map((r) => r[i]!.length));
        const needed = widest * 0.6 * font + 2 * pad + (i > 0 ? border : 0);
        expect(mins[i], column).toBeGreaterThanOrEqual(Math.ceil(needed));
      });
    },
  );
});
