export type Locale = "en" | "id";

export interface SitePage {
  locale: Locale;
  path: "/" | "/id/";
  hreflang: "en" | "id";
  ogLocale: "en_US" | "id_ID";
}

export interface FamilyApp {
  name: string;
  href: string;
}

const origin = "https://altalune.id";

export const site = {
  origin,
  base: "/opensheet/",
  pages: [
    { locale: "en", path: "/", hreflang: "en", ogLocale: "en_US" },
    { locale: "id", path: "/id/", hreflang: "id", ogLocale: "id_ID" },
  ] as readonly SitePage[],
  xDefault: "en" as Locale,
  apps: [
    { name: "Yasaku", href: `${origin}/yasaku/` },
    { name: "GOpenWA", href: `${origin}/gopenwa/` },
    { name: "OAgent", href: `${origin}/oagent/` },
    { name: "Othra", href: `${origin}/othra/` },
    { name: "OpenSheet", href: `${origin}/opensheet/` },
  ] as readonly FamilyApp[],
  loginUrl: "https://opensheet.altalune.id/login",
  githubRepo: "altalune-id/opensheet",
  githubUrl: "https://github.com/altalune-id/opensheet",
  skillUrl: "https://github.com/altalune-id/opensheet/tree/main/skills/opensheet-api",
  googleSetupUrl:
    "https://github.com/altalune-id/opensheet/blob/main/gworkspace/README.md#connecting-an-account",
  packageUrl: "https://github.com/altalune-id/opensheet/pkgs/container/opensheet",
  releasesUrl: "https://github.com/altalune-id/opensheet/releases",
  deployGuideUrl: "https://github.com/altalune-id/opensheet/blob/main/docs/deployment/opensheet.md",
  docsUrl: "https://github.com/altalune-id/opensheet/blob/main/docs/README.md",
  image: "ghcr.io/altalune-id/opensheet",
  hostedHost: "opensheet.altalune.id",
  termsUrl: "https://opensheet.altalune.id/terms",
  privacyUrl: "https://opensheet.altalune.id/privacy",
} as const;

export function pageUrl(page: SitePage): string {
  return site.origin + site.base + page.path.slice(1);
}

export function isNoindex(value: string | undefined): boolean {
  return value !== "false";
}
