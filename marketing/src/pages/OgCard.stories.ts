import type { Meta, StoryObj } from "@storybook/vue3-vite";
import { copy } from "../content";
import { mockProps } from "../mocks/mockProps";
import HeroFigure from "../mocks/HeroFigure.vue";
import type { Locale } from "../site";

function card(locale: Locale): StoryObj {
  return {
    render: () => ({
      components: { HeroFigure },
      setup: () => ({
        c: copy[locale],
        hero: mockProps(copy[locale].mocks).hero,
        logo: "apple-touch-icon.png",
      }),
      template: `
        <div class="relative grid h-[630px] w-[1200px] grid-cols-[1fr_640px] items-center gap-12 overflow-hidden bg-base-200 px-16">
          <div class="relative">
            <p class="flex items-center gap-3 font-display text-3xl font-semibold"><img :src="logo" alt="" class="size-10 rounded-field" />OpenSheet</p>
            <p class="mt-8 font-display text-[60px] leading-none font-semibold tracking-[-0.045em] text-balance">
              {{ c.hero.headline }}
            </p>
          </div>
          <HeroFigure :copy="hero" />
        </div>`,
    }),
  };
}

const meta: Meta = { title: "Page/OgCard", parameters: { layout: "fullscreen" } };
export default meta;

export const En = card("en");
export const Id = card("id");
