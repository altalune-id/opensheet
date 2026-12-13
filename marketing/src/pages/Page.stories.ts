import type { Meta, StoryObj } from "@storybook/vue3-vite";
import { copy } from "../content";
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
import { site } from "../site";
import HomePage from "./HomePage.vue";

const c = copy.en;
const components = {
  ControlSection,
  FaqSection,
  FinalCtaSection,
  HeroSection,
  PlugInSection,
  PricingSection,
  QuerySection,
  OpenSourceSection,
  TrustSection,
  WritesSection,
  SiteFooter,
  HomePage,
};

function story(template: string): StoryObj {
  return { render: () => ({ components, setup: () => ({ c, site }), template }) };
}

const meta: Meta = { title: "Page", parameters: { layout: "fullscreen" } };
export default meta;

export const Hero = story(`<HeroSection :copy="c.hero" :mocks="c.mocks" />`);
export const HowItWorks = story(`<PlugInSection :copy="c.plugIn" :mocks="c.mocks" />`);
export const Query = story(`<QuerySection :copy="c.query" :mocks="c.mocks" />`);
export const Writes = story(`<WritesSection :copy="c.writes" :mocks="c.mocks" />`);
export const KeysAndCaching = story(
  `<ControlSection :keys="c.keys" :caching="c.caching" :mocks="c.mocks" />`,
);
export const Trust = story(`<TrustSection :copy="c.trust" :mocks="c.mocks" />`);
export const OpenSource = story(`<OpenSourceSection :copy="c.openSource" />`);
export const Pricing = story(`<PricingSection :copy="c.pricing" />`);
export const Faq = story(`<FaqSection :copy="c.faq" />`);
export const FinalCta = story(`<FinalCtaSection :copy="c.finalCta" :pricing="c.pricing" />`);
export const Footer = story(`
  <SiteFooter
    :apps="[...site.apps]"
    :legal="[{ label: c.footer.terms, href: site.termsUrl }, { label: c.footer.privacy, href: site.privacyUrl }]"
    :resources="[{ label: c.footer.github, href: site.githubUrl }]"
    :tagline="c.footer.tagline"
    :copyright="c.footer.copyright"
    locale-href="#"
    :locale-label="c.nav.localeLabel"
    :column-titles="c.footer.columnTitles"
  />`);
export const Full = story(`<HomePage locale="en" />`);
export const FullId = story(`<HomePage locale="id" />`);
