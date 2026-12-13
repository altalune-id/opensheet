import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vite-plus/test";
import { columns, preset2Link, rowObject, sheetPath, urlChip } from "../mocks/demo";
import { mockProps } from "../mocks/mockProps";
import { site } from "../site";
import { copy, type SiteCopy } from ".";

const repo = resolve(import.meta.dirname, "../../..");
const read = (path: string) => readFileSync(resolve(repo, path), "utf8");
const surfaces = read("docs/surfaces/opensheet.md");
const routes = [
  ...read("docs/multitenancy/opensheet.md").matchAll(/^(GET|POST|PUT|PATCH|DELETE)\s+(\S+)$/gm),
].map(([, method, path]) => ({
  method: method!,
  re: new RegExp(`^${path!.replace(/\{[a-z]+\}/g, "[^/]+")}$`),
}));
const hasRoute = (method: string, path: string) =>
  routes.some((r) => r.method === method && r.re.test(path));

function localeValue(file: string, key: string): string {
  const line = read(`internal/i18n/locales/${file}`)
    .split("\n")
    .find((l) => l.startsWith(`${key}:`));
  return JSON.parse(line!.slice(key.length + 1).trim());
}

const locales = { en: "active.en-US.yaml", id: "active.id-ID.yaml" } as const;

const operators = [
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
];

function parseQuery(query: string) {
  const params = new URLSearchParams(query.replace(/^\?/, ""));
  for (const key of params.keys()) expect(["where", "sort", "limit", "cursor"]).toContain(key);
  for (const clause of params.getAll("where")) {
    const [col, op, ...rest] = clause.split(":");
    expect(columns as readonly string[]).toContain(col);
    const [hint, name] = op!.includes(".") ? op!.split(".") : [undefined, op!];
    if (hint) expect(["num", "date"]).toContain(hint);
    expect(operators).toContain(name);
    if (name === "empty" || name === "present") expect(rest).toHaveLength(0);
    else expect(rest.join(":").length).toBeGreaterThan(0);
  }
  for (const sort of params.getAll("sort")) {
    expect(sort).toMatch(/^[a-z_]+:((num|date)\.)?(asc|desc)$/);
    expect(columns as readonly string[]).toContain(sort.split(":")[0]);
  }
  const limit = params.get("limit");
  if (limit) {
    expect(Number(limit)).toBeGreaterThanOrEqual(1);
    expect(Number(limit)).toBeLessThanOrEqual(1000);
  }
}

function strings(value: unknown): string[] {
  if (typeof value === "string") return [value];
  if (Array.isArray(value)) return value.flatMap(strings);
  if (value && typeof value === "object") return Object.values(value).flatMap(strings);
  return [];
}

const pm = {
  en: {
    navCta: "Get started",
    cta: "Publish your first tab",
    secondary: "See a query",
    phrases: ["for your website", "for your order form", "for your app"],
    sub: "Keep products, stock and orders in Google Sheets. OpenSheet turns a tab into a JSON API your site can read and your forms can write to.",
    chips: ["Free at launch", "Apache‑2.0", "Hosted or self-hosted"],
    caption: "products tab → JSON",
    plugInEyebrow: "01 / How it works",
    plugInTitle: "From sheet to API in three steps",
    stepBodies: [
      "Pick the spreadsheet you want to share. OpenSheet sees only that file.",
      "Give it a short name for its URL. Turn on writes if a form should add rows.",
      "Call the URL with your key and get the rows back as JSON.",
    ],
    queryTitle: "Ask for exactly the rows you need.",
    queryBody:
      "Filter, sort and page with plain URL parameters: in-stock products, cheapest first, 20 at a time. A typo returns a 400 error, never the whole tab.",
    queryNote:
      "Every value comes back as a string. Add num. or date. to compare values as numbers or dates.",
    writesTitle: "Let your forms write back.",
    writes:
      "Allow writes on a tab and your order form can add rows. Updates change only the columns you send. A retry with the same Idempotency‑Key writes once, and an update with the row’s ETag stops if someone changed the row first.",
    deletes: "Deletes need a deleted_at column, so the row stays in your sheet.",
    keysTitle: "One key for each job.",
    keys: "Give your website a read-only key and your order form a write key. Limit each key to the sheets it needs and revoke it any time. Keys expire within a year, and OpenSheet stores only a hash.",
    cachingTitle: "Fast pages that go easy on Google’s quotas.",
    cachingBody:
      "Reads come from a snapshot that stays fresh for 30 seconds, or the time you set per sheet. Changed a price? Purge the cache and the next read goes to Google.",
    trust:
      "OpenSheet asks Google for the files you pick and your email address. The rest of your Drive stays closed to it. Using a service account? Share only the sheets you want.",
    eyebrows: [
      "02 / Query",
      "03 / Writes",
      "04 / Keys",
      "05 / Caching",
      "06 / Your data",
      "07 / Open source",
    ],
    openSourceBody:
      "OpenSheet is open source under Apache‑2.0. Use the hosted app, or run one Docker image with a database.",
    headline: "Your spreadsheet is the backend",
    cloudTitle: "Use the hosted app",
    cloudBody: "Sign in, connect Google and publish your first tab.",
    cloudPoints: ["Nothing to install", "Updates handled for you", "Free at launch"],
    self: {
      title: "Host it yourself",
      body: "One Docker image or one binary serves both the console and the API.",
      docker: "Docker image",
      binary: "Single binary",
      binaryLink: "Download from Releases",
      db: "SQLite to try it, Postgres for production.",
      deployLabel: "Deployment guide",
      docsLabel: "Docs",
      googleLinkLabel: "Set up Google access",
      skillLine: "Building with a coding agent? Give it the opensheet-api skill.",
      skillLink: "opensheet-api skill",
    },
    pricingTag: "Pricing",
    selfHostA: "Yes. OpenSheet is open source under Apache‑2.0:",
    layoutQ: "Does my sheet need a special layout?",
    faq4: "Headers in row 1 and an id column, plus a deleted_at column if you want deletes. OpenSheet can add the id column for you.",
    traffic:
      "Google Sheets has per-minute quotas, so OpenSheet suits small apps, prototypes and internal tools. The cache and ETag replies (304) keep most reads off Google. Your data stays in a sheet you own.",
    appsScript: {
      q: "Why not write an Apps Script web app?",
      a: "You can. OpenSheet gives you the parts you would otherwise write and maintain yourself: filters and sorting in the URL, a cache per sheet, keys scoped to chosen sheets that expire, and retries that never add a row twice.",
    },
  },
  id: {
    navCta: "Mulai",
    cta: "Publikasikan tab pertama",
    secondary: "Lihat contoh query",
    phrases: ["untuk website Anda", "untuk formulir pesanan", "untuk aplikasi Anda"],
    sub: "Simpan produk, stok, dan pesanan di Google Sheets. OpenSheet mengubah satu tab menjadi JSON API yang bisa dibaca website Anda dan ditulis oleh formulir Anda.",
    chips: ["Gratis saat peluncuran", "Apache‑2.0", "Hosted atau pasang sendiri"],
    caption: "tab products → JSON",
    plugInEyebrow: "01 / Cara kerja",
    plugInTitle: "Dari sheet ke API dalam tiga langkah",
    stepBodies: [
      "Pilih spreadsheet yang ingin Anda bagikan. OpenSheet hanya melihat file itu.",
      "Beri nama singkat untuk URL-nya. Aktifkan penulisan jika formulir perlu menambah baris.",
      "Panggil URL dengan kunci Anda dan terima barisnya sebagai JSON.",
    ],
    queryTitle: "Ambil hanya baris yang Anda perlukan.",
    queryBody:
      "Filter, urutkan, dan atur halaman lewat parameter URL biasa: produk yang masih ada stoknya, termurah dulu, 20 sekaligus. Salah ketik mengembalikan error 400, bukan seluruh tab.",
    queryNote:
      "Semua nilai dikembalikan sebagai string. Tambahkan num. atau date. untuk membandingkannya sebagai angka atau tanggal.",
    writesTitle: "Formulir Anda bisa menulis ke sheet.",
    writes:
      "Izinkan penulisan di satu tab dan formulir pesanan Anda bisa menambah baris. Pembaruan hanya mengubah kolom yang Anda kirim. Percobaan ulang dengan Idempotency‑Key yang sama hanya menulis sekali, dan pembaruan dengan ETag baris berhenti jika orang lain sudah mengubah baris itu.",
    deletes: "Penghapusan memerlukan kolom deleted_at, jadi barisnya tetap ada di sheet Anda.",
    keysTitle: "Satu kunci untuk tiap tugas.",
    keys: "Beri website Anda kunci baca saja dan formulir pesanan kunci tulis. Batasi tiap kunci ke sheet yang diperlukan, dan cabut kapan saja. Kunci kedaluwarsa paling lama dalam satu tahun, dan OpenSheet hanya menyimpan hash-nya.",
    cachingTitle: "Halaman cepat, kuota Google lebih awet.",
    cachingBody:
      "Pembacaan diambil dari snapshot yang segar selama 30 detik, atau waktu yang Anda atur per sheet. Baru mengubah harga? Bersihkan cache, dan pembacaan berikutnya diambil dari Google.",
    trust:
      "OpenSheet hanya meminta akses ke file yang Anda pilih dan alamat email Anda. Isi Drive lainnya tetap tertutup. Pakai service account? Bagikan hanya sheet yang Anda mau.",
    eyebrows: [
      "02 / Query",
      "03 / Penulisan",
      "04 / Kunci",
      "05 / Cache",
      "06 / Data Anda",
      "07 / Open source",
    ],
    openSourceBody:
      "OpenSheet open source dengan lisensi Apache‑2.0. Pakai versi hosted, atau jalankan satu image Docker dengan satu database.",
    headline: "Spreadsheet Anda jadi backend",
    cloudTitle: "Pakai versi hosted",
    cloudBody: "Masuk, hubungkan Google, lalu publikasikan tab pertama Anda.",
    cloudPoints: ["Tanpa instalasi", "Pembaruan kami yang urus", "Gratis saat peluncuran"],
    self: {
      title: "Pasang sendiri",
      body: "Satu image Docker atau satu binary melayani konsol dan API sekaligus.",
      docker: "Image Docker",
      binary: "Satu binary",
      binaryLink: "Unduh dari Releases",
      db: "SQLite untuk mencoba, Postgres untuk produksi.",
      deployLabel: "Panduan deployment",
      docsLabel: "Dokumentasi",
      googleLinkLabel: "Siapkan akses Google",
      skillLine: "Membangun dengan agen coding? Berikan skill opensheet-api.",
      skillLink: "skill opensheet-api",
    },
    pricingTag: "Harga",
    selfHostA: "Bisa. OpenSheet open source dengan lisensi Apache‑2.0:",
    layoutQ: "Apakah sheet saya perlu format khusus?",
    faq4: "Judul kolom di baris 1 dan satu kolom id, serta kolom deleted_at jika Anda ingin bisa menghapus. OpenSheet bisa menambahkan kolom id untuk Anda.",
    traffic:
      "Google Sheets punya kuota per menit, jadi OpenSheet cocok untuk aplikasi kecil, prototipe, dan tools internal. Cache dan balasan ETag (304) membuat sebagian besar pembacaan tidak sampai ke Google. Data Anda tetap di sheet milik Anda.",
    appsScript: {
      q: "Kenapa tidak membuat web app Apps Script saja?",
      a: "Bisa saja. OpenSheet menyediakan bagian yang biasanya harus Anda tulis dan rawat sendiri: filter dan urutan lewat URL, cache per sheet, kunci yang dibatasi ke sheet tertentu dan punya masa berlaku, serta percobaan ulang yang tidak menambah baris dua kali.",
    },
  },
};

const scopes = [
  "sheets:read",
  "sheets:write",
  "spreadsheets:read",
  "spreadsheets:write",
  "cache:purge",
];

describe.each(["en", "id"] as const)("copy %s", (locale) => {
  const c: SiteCopy = copy[locale];
  const all = strings(c);

  it("fits the head limits", () => {
    expect(c.meta.title.length).toBeLessThanOrEqual(60);
    expect(c.meta.description.length).toBeLessThanOrEqual(155);
  });

  it("has 3 phrases, 7 FAQ items, 3 steps and no copy bar", () => {
    expect(c.hero.phrases).toHaveLength(3);
    expect(c.faq.items).toHaveLength(7);
    expect(c.plugIn.steps).toHaveLength(3);
    expect("copyBar" in c).toBe(false);
  });

  it("uses the agreed CTA labels", () => {
    expect(c.nav.cta).toBe(pm[locale].navCta);
    expect(c.hero.primaryCta).toBe(pm[locale].cta);
    expect(c.finalCta.cta).toBe(pm[locale].cta);
    expect(c.openSource.cloud.cta).toBe(pm[locale].cta);
    expect(c.hero.secondaryCta).toBe(pm[locale].secondary);
    expect("githubCta" in c.hero).toBe(false);
  });

  it("carries the approved copy review", () => {
    const p = pm[locale];
    expect(c.hero.phrases).toEqual(p.phrases);
    expect(c.hero.sub).toBe(p.sub);
    expect(c.hero.chips).toEqual(p.chips);
    expect(c.hero.caption).toBe(p.caption);
    expect(c.hero.headline).toBe(p.headline);
    expect(c.meta.ogTitle).toBe(p.headline);
    expect(c.plugIn.eyebrow).toBe(p.plugInEyebrow);
    expect(c.plugIn.title).toBe(p.plugInTitle);
    expect(c.plugIn.steps.map((s) => s.body)).toEqual(p.stepBodies);
    expect(c.plugIn.steps.every((s) => !("typed" in s))).toBe(true);
    expect(c.query.title).toBe(p.queryTitle);
    expect(c.query.body).toBe(p.queryBody);
    expect(c.query.note).toBe(p.queryNote);
    expect(c.writes.title).toBe(p.writesTitle);
    expect(c.writes.body).toBe(p.writes);
    expect(c.writes.deletes).toBe(p.deletes);
    expect(c.keys.title).toBe(p.keysTitle);
    expect(c.keys.body).toBe(p.keys);
    expect(c.caching.title).toBe(p.cachingTitle);
    expect(c.caching.body).toBe(p.cachingBody);
    expect(c.trust.body).toBe(p.trust);
    expect(
      [c.query, c.writes, c.keys, c.caching, c.trust, c.openSource].map((s) => s.eyebrow),
    ).toEqual(p.eyebrows);
    expect(c.openSource.body).toBe(p.openSourceBody);
    expect(c.openSource.cloud.title).toBe(p.cloudTitle);
    expect(c.openSource.cloud.body).toBe(p.cloudBody);
    expect(c.openSource.cloud.points).toEqual(p.cloudPoints);
    expect(c.openSource.self).toEqual(p.self);
    expect(c.pricing.tag).toBe(p.pricingTag);
    expect(c.faq.items[6]!.a).toBe(p.selfHostA);
    expect(c.faq.items.find((x) => x.q === p.layoutQ)!.a).toBe(p.faq4);
    expect(c.faq.items[3]!.a).toBe(p.traffic);
    expect(c.faq.items[1]).toEqual(p.appsScript);
    expect(c.faq.items[0]!.q).toMatch(/code|coding/);
    expect(c.openSource.self.googleLinkLabel.length).toBeGreaterThan(0);
  });

  it("writes every preset query in the documented grammar", () => {
    for (const p of c.query.presets) parseQuery(p.query);
    expect(c.query.presets.map((p) => p.expected)).toEqual([
      [1, 2, 3],
      [0, 4, 2],
      [0, 4, 3],
    ]);
    expect(c.query.presets.map((p) => p.matched)).toEqual([
      [1, 2, 3],
      [0, 2, 3, 4],
      [0, 3, 4],
    ]);
    expect(c.query.presets.map((p) => p.query)).toEqual([
      "?where=stock:num.gt:0&sort=price:num.asc&limit=20",
      "?where=price:num.gte:80000&sort=price:num.asc&limit=3",
      "?where=stock:num.lt:5&sort=stock:num.asc",
    ]);
  });

  it("shows a Link line only on preset 2, in the real header shape", () => {
    expect(c.query.presets.map((p) => p.link)).toEqual([undefined, preset2Link, undefined]);
    const target = new URLSearchParams(c.query.presets[1]!.query.slice(1));
    const link = new URLSearchParams(preset2Link.match(/^<\?([^>]*)>/)![1]);
    const keys = [...link.keys()];
    expect(keys).toEqual([...keys].sort());
    for (const [key, value] of target) expect(link.get(key)).toBe(value);
    expect(preset2Link).toBe(
      '<?cursor=…&limit=3&sort=price%3Anum.asc&where=price%3Anum.gte%3A80000>; rel="next"',
    );
  });

  it("lists every documented operator", () => {
    expect(c.query.operators).toEqual(operators);
  });

  it("names only documented operators and hints", () => {
    for (const op of c.query.operators) expect(surfaces).toContain(`\`${op}\``);
    for (const p of c.query.presets)
      for (const hint of p.query.match(/\b(num|date)\./g) ?? []) expect(surfaces).toContain(hint);
  });

  it("uses real routes for every sample", () => {
    expect(hasRoute("GET", sheetPath)).toBe(true);
    expect(hasRoute("GET", `${sheetPath}/rows/p-03`)).toBe(true);
    expect(hasRoute("POST", `${sheetPath}/rows`)).toBe(true);
    expect(hasRoute("GET", new URL(urlChip).pathname)).toBe(true);
    expect(c.query.base).toBe(sheetPath);
  });

  it("reads one row per hero frame, so the card shows one object", () => {
    const hero = mockProps(c.mocks).hero;
    expect(hero.cycle).toEqual([2, 1, 3]);
    expect(hero.requests).toHaveLength(hero.cycle.length);
    hero.cycle.forEach((row, i) => {
      const id = rowObject(row).id!;
      expect(hero.requests[i]).toBe(`GET …/sheets/products/rows/${id}`);
      expect(hasRoute("GET", `${sheetPath}/rows/${id}`)).toBe(true);
    });
    expect(hero.scopes).toEqual(["sheets:read"]);
  });

  it("fetches the tab on the how-it-works card", () => {
    const fetch = mockProps(c.mocks).fetch;
    expect(fetch.request).toBe("GET …/sheets/products");
    expect(hasRoute("GET", sheetPath)).toBe(true);
    expect(fetch.status).toBe("200");
    expect(fetch.row).toEqual(rowObject(0));
  });

  it("brands the product OpenSheet and keeps code names lowercase", () => {
    for (const str of all) {
      const bare = str
        .replace(/https?:\/\/\S+|\S+\.altalune\.id|ghcr\.io\/\S+/g, "")
        .replace(/opensheet-api/g, "");
      expect(bare, str).not.toMatch(/\bopensheet\b/);
    }
    expect(c.meta.title.startsWith("OpenSheet")).toBe(true);
    expect(c.footer.copyright).toBe(`© ${__BUILD_YEAR__} altalune.id`);
  });

  it("returns three rows for every preset, so the JSON pane is never half empty", () => {
    for (const p of c.query.presets) expect(p.expected).toHaveLength(3);
    const second = c.query.presets[1]!;
    expect(second.matched.length).toBeGreaterThan(second.expected.length);
  });

  it("makes no AI claim anywhere", () => {
    expect("ai" in c).toBe(false);
    for (const str of all) expect(str, str).not.toMatch(/\bAI\b|\bMCP\b|ChatGPT|Claude/);
  });

  it("keeps the skill as one developer line", () => {
    expect("worksWith" in c).toBe(false);
    expect(c.openSource.self.skillLine).toBe(pm[locale].self.skillLine);
    expect(c.openSource.self.skillLine).toContain(c.openSource.self.skillLink);
  });

  it("states the open-source facts from the repo", () => {
    expect(read("LICENSE")).toContain("Apache License");
    expect(c.openSource.license).toBe("Apache-2.0");
    expect(site.image).toBe("ghcr.io/altalune-id/opensheet");
    expect(read(".github/workflows/dev.yml")).toContain(
      "ghcr.io/${{ github.repository_owner }}/opensheet",
    );
  });

  it("matches the console labels", () => {
    const file = locales[locale];
    expect(c.mocks.pickFromDrive).toBe(localeValue(file, "spreadsheets.pick_from_drive"));
    expect(c.mocks.writable).toBe(localeValue(file, "sheets.writable_badge"));
    expect(c.mocks.fromCache).toBe(localeValue(file, "sheets.badge_cached"));
    expect(c.mocks.fromGoogle).toBe(localeValue(file, "sheets.badge_fresh"));
    expect(c.mocks.purge).toBe(localeValue(file, "sheets.purge"));
  });

  it("makes no timed promise", () => {
    for (const s of all)
      expect(s, s).not.toMatch(/in minutes|in seconds|dalam hitungan (menit|detik)/i);
  });

  it("names real Google scopes", () => {
    expect(c.trust.scopes).toEqual(["drive.file", "email"]);
    const connect = read("gworkspace/connect.go");
    expect(connect).toContain('"https://www.googleapis.com/auth/drive.file"');
    expect(connect).toContain('"email"');
  });

  it("follows the copy rules", () => {
    for (const s of all) {
      expect(s).not.toMatch(
        /unlimited|real-?time|tanpa batas|waktu nyata|keyless|without a key|\bno key\b|tanpa kunci|public sheet|sheet publik|\bMCP\b|\$|USD|provider/i,
      );
      expect(s).not.toMatch(/\b(ChatGPT|Claude|Gemini|Cursor)\b/);
      expect(s).not.toMatch(/\bRp\s?\d|\bRp\b/);
    }
    for (const s of [...strings(c.pricing), ...strings(c.faq)])
      expect(s).not.toMatch(/\d\s*(k|rb)\b/i);
    for (const s of all)
      for (const scope of s.match(/\b[a-z]+:(read|write|purge)\b/g) ?? [])
        expect(scopes).toContain(scope);
  });
});

function shape(value: unknown): unknown {
  if (typeof value === "string") return "string";
  if (Array.isArray(value)) return value.map(shape);
  if (value && typeof value === "object")
    return Object.fromEntries(Object.entries(value).map(([k, v]) => [k, shape(v)]));
  return typeof value;
}

describe("locales", () => {
  it("keeps EN and ID in step", () => {
    expect(shape(copy.id)).toEqual(shape(copy.en));
    expect(strings(copy.id)).toHaveLength(strings(copy.en).length);
  });
});
