export const columns = ["id", "name", "price", "stock"] as const;

export const rows: readonly (readonly string[])[] = [
  ["p-01", "Canvas cap", "85000", "0"],
  ["p-02", "Enamel mug", "65000", "22"],
  ["p-03", "Tote bag", "120000", "14"],
  ["p-04", "Linen apron", "150000", "4"],
  ["p-05", "Sling bag", "95000", "0"],
];

export const tab = "products";

export const sheetPath = `/api/v1/orgs/acme/projects/shop/sheets/${tab}`;

export function rowObject(index: number): Record<string, string> {
  const row = rows[index]!;
  return Object.fromEntries(columns.map((column, i) => [column, row[i]!]));
}

export const writeBody = { id: "p-06", name: "Bucket hat", price: "110000", stock: "8" };

export const newRow = ["p-06", "Bucket hat", "110000", "8"] as const;

export const urlChip = `https://opensheet.altalune.id${sheetPath}`;

export const preset2Link =
  '<?cursor=…&limit=3&sort=price%3Anum.asc&where=price%3Anum.gte%3A80000>; rel="next"';

export const keyPrefix = "osk_";
