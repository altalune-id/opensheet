import { describe, expect, it } from "vite-plus/test";
import { highlight } from "./highlight";

const curlCode = [
  'curl -X POST "$BASE/sheets/products/rows" \\',
  "  -H 'Content-Type: application/json' \\",
  '  -d \'{"name":"Bucket hat"}\'',
].join("\n");
const jsonCode = JSON.stringify({ id: "p-03", name: "Tote bag", stock: "14" }, null, 2);
const textCode = '> sheet_read { "slug": "products" }\nstatus: "ok"';

const join = (lines: ReturnType<typeof highlight>) =>
  lines.map((tokens) => tokens.map((t) => t.text).join("")).join("\n");

describe("highlight", () => {
  it.each([
    ["bash", curlCode],
    ["json", jsonCode],
    ["text", textCode],
  ] as const)("gives back the %s input exactly", (lang, code) => {
    expect(join(highlight(code, lang))).toBe(code);
  });

  it("marks JSON keys, strings and numbers", () => {
    const tokens = highlight('{ "to": "628", "n": 3, "u": "https://x.test/a" }', "json").flat();
    expect(tokens.find((t) => t.text === '"to"')?.kind).toBe("key");
    expect(tokens.find((t) => t.text === '"628"')?.kind).toBe("str");
    expect(tokens.find((t) => t.text === "3")?.kind).toBe("url");
    expect(tokens.find((t) => t.text === '"https://x.test/a"')?.kind).toBe("url");
  });

  it("marks curl flags, the URL and quoted strings", () => {
    const tokens = highlight(curlCode, "bash").flat();
    expect(tokens.find((t) => t.text === "-X")?.kind).toBe("key");
    expect(tokens.find((t) => t.text === '"$BASE/sheets/products/rows"')?.kind).toBe("url");
    expect(tokens.find((t) => t.text === "'Content-Type: application/json'")?.kind).toBe("str");
    expect(tokens.find((t) => t.text === "\\")?.kind).toBe("muted");
  });

  it("marks the prompt sign and the tool name in the text sample", () => {
    const tokens = highlight(textCode, "text").flat();
    expect(tokens[0]).toEqual({ text: ">", kind: "muted" });
    expect(tokens.find((t) => t.text === "sheet_read")?.kind).toBe("key");
  });
});
