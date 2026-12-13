<script setup lang="ts">
import { useHead } from "@unhead/vue";
import { computed, provide } from "vue";
import { pauseLabelsKey } from "../components/pauseLabels";
import { copy as allCopy } from "../content";
import ControlSection from "../sections/ControlSection.vue";
import FaqSection from "../sections/FaqSection.vue";
import FinalCtaSection from "../sections/FinalCtaSection.vue";
import HeroSection from "../sections/HeroSection.vue";
import PlugInSection from "../sections/PlugInSection.vue";
import PricingSection from "../sections/PricingSection.vue";
import QuerySection from "../sections/QuerySection.vue";
import OpenSourceSection from "../sections/OpenSourceSection.vue";
import TrustSection from "../sections/TrustSection.vue";
import WritesSection from "../sections/WritesSection.vue";
import SiteFooter from "../shared/components/SiteFooter.vue";
import SiteNav from "../shared/components/SiteNav.vue";
import { pageHead } from "../seo";
import { type Locale, site } from "../site";

const props = defineProps<{ locale: Locale }>();

const c = computed(() => allCopy[props.locale]);
const other = computed(() => site.pages.find((page) => page.locale !== props.locale)!);
const localeHref = computed(() => site.base + other.value.path.slice(1));
const localeNames = { en: "English", id: "Bahasa Indonesia" } as const;
const locales = computed(() =>
  site.pages.map((page) => ({
    code: page.locale.toUpperCase(),
    href: site.base + page.path.slice(1),
    hreflang: page.hreflang,
    name: localeNames[page.locale],
    current: page.locale === props.locale,
  })),
);
const github = computed(() => ({
  href: site.githubUrl,
  label: c.value.nav.githubLabel,
  stars: __GITHUB_STARS__,
}));
const pause = computed(() => ({
  pauseLabel: c.value.nav.pauseLabel,
  playLabel: c.value.nav.playLabel,
}));
provide(pauseLabelsKey, pause);
const logo = `${import.meta.env.BASE_URL}opensheet-mark-16.svg`;

useHead(pageHead(props.locale, __SITE_NOINDEX__));
</script>

<template>
  <a
    href="#main"
    class="btn btn-sm sr-only z-[60] focus:not-sr-only focus:min-h-8 focus:px-4 focus:fixed focus:top-4 focus:left-4"
    >{{ c.nav.skipLabel }}</a
  >
  <SiteNav
    app-name="OpenSheet"
    :logo-src="logo"
    :links="c.nav.links"
    :cta-label="c.nav.cta"
    :cta-href="site.loginUrl"
    cta-class="btn btn-primary"
    :locales="locales"
    :locale-label="c.nav.languageLabel"
    :theme-label="c.nav.themeLabel"
    :menu-label="c.nav.menuLabel"
    :github="github"
  />
  <main id="main" tabindex="-1" class="outline-none">
    <HeroSection :copy="c.hero" :mocks="c.mocks" />
    <PlugInSection :copy="c.plugIn" :mocks="c.mocks" />
    <QuerySection :copy="c.query" :mocks="c.mocks" />
    <WritesSection :copy="c.writes" :mocks="c.mocks" />
    <ControlSection :keys="c.keys" :caching="c.caching" :mocks="c.mocks" />
    <TrustSection :copy="c.trust" :mocks="c.mocks" />
    <OpenSourceSection :copy="c.openSource" />
    <PricingSection :copy="c.pricing" />
    <FaqSection :copy="c.faq" />
    <FinalCtaSection :copy="c.finalCta" :pricing="c.pricing" />
  </main>
  <SiteFooter
    :apps="[...site.apps]"
    :legal="[
      { label: c.footer.terms, href: site.termsUrl },
      { label: c.footer.privacy, href: site.privacyUrl },
    ]"
    :resources="[{ label: c.footer.github, href: site.githubUrl }]"
    :tagline="c.footer.tagline"
    :copyright="c.footer.copyright"
    :locale-href="localeHref"
    :locale-label="c.nav.localeLabel"
    :column-titles="c.footer.columnTitles"
  >
    <template #brand>
      <p class="mb-2 flex items-center gap-2 font-display text-lg font-semibold">
        <img :src="logo" alt="" width="28" height="28" class="size-7 rounded-field" />OpenSheet
      </p>
    </template>
  </SiteFooter>
</template>
