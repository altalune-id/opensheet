import { describe, expect, it } from "vite-plus/test";
import { presetQueries, queryWire } from "../content/shared";
import { columns, newRow, rowObject, rows, sheetPath, urlChip, writeBody } from "./demo";
import { mockProps } from "./mockProps";
import { en } from "../content/en";

describe("demo data", () => {
  it("turns a row into an object of strings", () => {
    expect(rowObject(2)).toEqual({ id: "p-03", name: "Tote bag", price: "120000", stock: "14" });
    for (const i of rows.keys()) {
      const row = rowObject(i);
      expect(Object.keys(row)).toEqual([...columns]);
      for (const value of Object.values(row)) expect(typeof value).toBe("string");
    }
  });

  it("writes a supplied id that matches the new row", () => {
    expect(newRow[0]).toBe("p-06");
    expect(writeBody.id).toBe(newRow[0]);
    expect(Object.values(writeBody)).toEqual([...newRow]);
    expect(writeBody.id).not.toMatch(/^[\w-]{21}$/);
    for (const value of Object.values(writeBody)) expect(typeof value).toBe("string");
  });

  it("builds the url chip from the sheet path", () => {
    expect(urlChip).toBe(`https://opensheet.altalune.id${sheetPath}`);
    expect(sheetPath).toBe("/api/v1/orgs/acme/projects/shop/sheets/products");
  });

  it("returns what the server returns for each preset, ties by row order", () => {
    expect(presetQueries.map((p) => p.matched)).toEqual([
      [1, 2, 3],
      [0, 2, 3, 4],
      [0, 3, 4],
    ]);
    expect(presetQueries.map((p) => p.expected)).toEqual([
      [1, 2, 3],
      [0, 4, 2],
      [0, 4, 3],
    ]);
  });

  it("shows all 11 documented operators", () => {
    expect(queryWire.operators).toEqual([
      "eq",
      "ne",
      "gt",
      "gte",
      "lt",
      "lte",
      "contains",
      "starts",
      "in",
      "empty",
      "present",
    ]);
  });

  it("cycles the hero through p-03, p-02 and p-04", () => {
    const hero = mockProps(en.mocks).hero;
    expect(hero.cycle).toEqual([2, 1, 3]);
    expect(hero.cycle.map((i) => rowObject(i).id)).toEqual(["p-03", "p-02", "p-04"]);
  });

  it("offers cache:purge on the key form, unchecked", () => {
    expect(mockProps(en.mocks).key.copy.scopes).toEqual([
      { id: "sheets:read", checked: true },
      { id: "sheets:write", checked: false },
      { id: "cache:purge", checked: false },
    ]);
  });
});
