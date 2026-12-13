import { preset2Link, sheetPath } from "../mocks/demo";

export const presetQueries = [
  {
    query: "?where=stock:num.gt:0&sort=price:num.asc&limit=20",
    matched: [1, 2, 3],
    expected: [1, 2, 3],
  },
  {
    query: "?where=price:num.gte:80000&sort=price:num.asc&limit=3",
    matched: [0, 2, 3, 4],
    expected: [0, 4, 2],
    link: preset2Link,
  },
  { query: "?where=stock:num.lt:5&sort=stock:num.asc", matched: [0, 3, 4], expected: [0, 4, 3] },
] as const;

export const queryWire = {
  operators: ["eq", "ne", "gt", "gte", "lt", "lte", "contains", "starts", "in", "empty", "present"],
  base: sheetPath,
  auth: "Authorization: Bearer osk_…",
};
