export interface Section {
  eyebrow: string;
  title: string;
  body: string;
}

export interface Preset {
  label: string;
  query: string;
  matched: number[];
  expected: number[];
  link?: string;
}

export interface SiteCopy {
  meta: { title: string; description: string; ogTitle: string; ogDescription: string };
  nav: {
    links: { label: string; href: string }[];
    cta: string;
    themeLabel: string;
    pauseLabel: string;
    playLabel: string;
    languageLabel: string;
    githubLabel: string;
    menuLabel: string;
    skipLabel: string;
    localeLabel: string;
  };
  hero: {
    eyebrow: string;
    headline: string;
    phrases: string[];
    sub: string;
    primaryCta: string;
    secondaryCta: string;
    chips: string[];
    caption: string;
  };
  plugIn: {
    eyebrow: string;
    title: string;
    steps: { title: string; body: string }[];
  };
  query: Section & {
    operatorsLabel: string;
    operators: string[];
    presetLabel: string;
    note: string;
    base: string;
    auth: string;
    presets: Preset[];
  };
  writes: Section & { deletes: string };
  keys: Section;
  caching: Section;
  trust: Section & { scopes: string[] };
  openSource: Section & {
    license: string;
    githubLabel: string;
    cloud: { title: string; body: string; cta: string; points: string[] };
    self: {
      title: string;
      body: string;
      docker: string;
      binary: string;
      binaryLink: string;
      db: string;
      deployLabel: string;
      docsLabel: string;
      googleLinkLabel: string;
      skillLine: string;
      skillLink: string;
    };
  };
  pricing: { tag: string; body: string };
  faq: { eyebrow: string; title: string; items: { q: string; a: string }[] };
  finalCta: { title: string; cta: string };
  footer: {
    tagline: string;
    columnTitles: { apps: string; legal: string; resources: string };
    terms: string;
    privacy: string;
    github: string;
    copyright: string;
  };
  mocks: {
    heroAlt: string;
    queryAlt: string;
    writeAlt: string;
    keysAlt: string;
    cacheAlt: string;
    trustAlt: string;
    pickFromDrive: string;
    writable: string;
    fromCache: string;
    fromGoogle: string;
    purge: string;
    shownOnce: string;
    keyName: string;
    keyExpires: string;
    submit: string;
    files: { name: string; picked: boolean }[];
    access: string;
    ttl: string;
  };
}
