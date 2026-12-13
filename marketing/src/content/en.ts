import type { SiteCopy } from "./types";
import { presetQueries, queryWire } from "./shared";

const presetLabels = ["In stock, cheapest first", "Price 80000 and up, 3 at a time", "Low stock"];

export const en: SiteCopy = {
  meta: {
    title: "OpenSheet: turn Google Sheets into a JSON API",
    description:
      "Publish a Google Sheets tab as a JSON API. Filter, sort and write rows with scoped keys. Only sees files you pick. Great for small apps.",
    ogTitle: "Your spreadsheet is the backend",
    ogDescription:
      "Publish a Google Sheets tab as a JSON API. Filter, sort and write rows with scoped keys. Only sees files you pick. Great for small apps.",
  },
  nav: {
    links: [
      { label: "How it works", href: "#how-it-works" },
      { label: "Query", href: "#query" },
      { label: "Writes", href: "#writes" },
      { label: "FAQ", href: "#faq" },
    ],
    cta: "Get started",
    themeLabel: "Toggle theme",
    pauseLabel: "Pause animation",
    playLabel: "Play animation",
    languageLabel: "Language",
    githubLabel: "OpenSheet on GitHub",
    menuLabel: "Menu",
    skipLabel: "Skip to content",
    localeLabel: "Bahasa Indonesia",
  },
  hero: {
    eyebrow: "Free and open source",
    headline: "Your spreadsheet is the backend",
    phrases: ["for your website", "for your order form", "for your app"],
    sub: "Keep products, stock and orders in Google Sheets. OpenSheet turns a tab into a JSON API your site can read and your forms can write to.",
    primaryCta: "Publish your first tab",
    secondaryCta: "See a query",
    chips: ["Free at launch", "Apache‑2.0", "Hosted or self-hosted"],
    caption: "products tab → JSON",
  },
  plugIn: {
    eyebrow: "01 / How it works",
    title: "From sheet to API in three steps",
    steps: [
      {
        title: "Connect Google.",
        body: "Pick the spreadsheet you want to share. OpenSheet sees only that file.",
      },
      {
        title: "Publish a tab.",
        body: "Give it a short name for its URL. Turn on writes if a form should add rows.",
      },
      {
        title: "Fetch your rows.",
        body: "Call the URL with your key and get the rows back as JSON.",
      },
    ],
  },
  query: {
    eyebrow: "02 / Query",
    title: "Ask for exactly the rows you need.",
    body: "Filter, sort and page with plain URL parameters: in-stock products, cheapest first, 20 at a time. A typo returns a 400 error, never the whole tab.",
    operatorsLabel: "Operators",
    presetLabel: "Example queries",
    note: "Every value comes back as a string. Add num. or date. to compare values as numbers or dates.",
    ...queryWire,
    operators: [...queryWire.operators],
    presets: presetQueries.map((p, i) => ({
      ...p,
      matched: [...p.matched],
      expected: [...p.expected],
      label: presetLabels[i]!,
    })),
  },
  writes: {
    eyebrow: "03 / Writes",
    title: "Let your forms write back.",
    body: "Allow writes on a tab and your order form can add rows. Updates change only the columns you send. A retry with the same Idempotency‑Key writes once, and an update with the row’s ETag stops if someone changed the row first.",
    deletes: "Deletes need a deleted_at column, so the row stays in your sheet.",
  },
  keys: {
    eyebrow: "04 / Keys",
    title: "One key for each job.",
    body: "Give your website a read-only key and your order form a write key. Limit each key to the sheets it needs and revoke it any time. Keys expire within a year, and OpenSheet stores only a hash.",
  },
  caching: {
    eyebrow: "05 / Caching",
    title: "Fast pages that go easy on Google’s quotas.",
    body: "Reads come from a snapshot that stays fresh for 30 seconds, or the time you set per sheet. Changed a price? Purge the cache and the next read goes to Google.",
  },
  trust: {
    eyebrow: "06 / Your data",
    title: "We only see the files you pick.",
    body: "OpenSheet asks Google for the files you pick and your email address. The rest of your Drive stays closed to it. Using a service account? Share only the sheets you want.",
    scopes: ["drive.file", "email"],
  },
  openSource: {
    eyebrow: "07 / Open source",
    title: "Run it yourself.",
    body: "OpenSheet is open source under Apache‑2.0. Use the hosted app, or run one Docker image with a database.",
    license: "Apache-2.0",
    githubLabel: "View on GitHub",
    cloud: {
      title: "Use the hosted app",
      body: "Sign in, connect Google and publish your first tab.",
      cta: "Publish your first tab",
      points: ["Nothing to install", "Updates handled for you", "Free at launch"],
    },
    self: {
      title: "Host it yourself",
      body: "One Docker image or one binary serves both the console and the API.",
      docker: "Docker image",
      binary: "Single binary",
      binaryLink: "Download from Releases",
      db: "SQLite to try it, Postgres for production.",
      deployLabel: "Deployment guide",
      googleLinkLabel: "Set up Google access",
      docsLabel: "Docs",
      skillLine: "Building with a coding agent? Give it the opensheet-api skill.",
      skillLink: "opensheet-api skill",
    },
  },
  pricing: { tag: "Pricing", body: "Free at launch. We'll tell you before anything changes." },
  faq: {
    eyebrow: "08 / FAQ",
    title: "Questions",
    items: [
      {
        q: "Do I need to code?",
        a: "Not to publish a tab. Using the URL in a site needs a fetch call, which most no-code tools can make.",
      },
      {
        q: "Why not write an Apps Script web app?",
        a: "You can. OpenSheet gives you the parts you would otherwise write and maintain yourself: filters and sorting in the URL, a cache per sheet, keys scoped to chosen sheets that expire, and retries that never add a row twice.",
      },
      {
        q: "What can OpenSheet see in my Google Drive?",
        a: "Only the spreadsheets you pick, or share with your service account. Never the rest of your Drive.",
      },
      {
        q: "How much traffic can it handle?",
        a: "Google Sheets has per-minute quotas, so OpenSheet suits small apps, prototypes and internal tools. The cache and ETag replies (304) keep most reads off Google. Your data stays in a sheet you own.",
      },
      {
        q: "Does my sheet need a special layout?",
        a: "Headers in row 1 and an id column, plus a deleted_at column if you want deletes. OpenSheet can add the id column for you.",
      },
      { q: "Is it free?", a: "Yes, at launch. We will tell you before anything changes." },
      {
        q: "Can I host it myself?",
        a: "Yes. OpenSheet is open source under Apache‑2.0:",
      },
    ],
  },
  finalCta: { title: "Turn your sheet into an API today.", cta: "Publish your first tab" },
  footer: {
    tagline:
      "OpenSheet turns a Google Sheets tab into a JSON API. Pick a tab, publish it, and read and write rows from your website or app with a scoped key.",
    columnTitles: { apps: "Apps", legal: "Legal", resources: "Resources" },
    terms: "Terms",
    privacy: "Privacy",
    github: "GitHub",
    copyright: `© ${__BUILD_YEAR__} altalune.id`,
  },
  mocks: {
    heroAlt: "A spreadsheet row turns into a JSON response, fetched with a read-only key",
    queryAlt: "Example data in a products tab",
    writeAlt: "A form adds a row to a writable tab and gets 201",
    keysAlt: "A new key with read access only, shown once",
    cacheAlt: "Purging the cache makes the next read fetch from Google",
    trustAlt: "The Google picker with one spreadsheet chosen, access to that file only",
    pickFromDrive: "Pick from Google Drive",
    writable: "Writable",
    fromCache: "from cache",
    fromGoogle: "fetched from Google",
    purge: "Purge cache",
    shownOnce: "Shown once",
    keyName: "Website (read only)",
    keyExpires: "Expires in 1 year",
    submit: "Add row",
    files: [
      { name: "Shop inventory", picked: true },
      { name: "Payroll 2026", picked: false },
      { name: "Family budget", picked: false },
    ],
    access: "Access: this file only",
    ttl: "TTL 30s",
  },
};
