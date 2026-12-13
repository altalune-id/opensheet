<script setup lang="ts">
import type { SiteCopy } from "../content";
import PausableStage from "../components/PausableStage.vue";
import PhraseRotator from "../components/PhraseRotator.vue";
import HeroFigure from "../mocks/HeroFigure.vue";
import { mockProps } from "../mocks/mockProps";
import { site } from "../site";

const props = defineProps<{ copy: SiteCopy["hero"]; mocks: SiteCopy["mocks"] }>();

const hero = mockProps(props.mocks).hero;
</script>

<template>
  <section
    id="top"
    class="mx-auto max-w-6xl px-4 pt-[clamp(40px,6vw,88px)] pb-[clamp(56px,7vw,104px)] md:px-8"
  >
    <p
      class="mb-5 inline-flex h-7 items-center gap-2 rounded-full border border-base-300 px-3 font-mono text-xs text-muted"
    >
      <span class="size-1.5 rounded-full bg-primary"></span>{{ copy.eyebrow }}
    </p>
    <h1 class="font-display text-display-1 font-semibold text-balance">
      {{ copy.headline }}<br />
      <PhraseRotator :phrases="copy.phrases" />
    </h1>
    <span class="sr-only">{{ copy.phrases.slice(1).join(", ") }}</span>
    <div class="mt-[clamp(32px,4vw,56px)] flex flex-col gap-[clamp(32px,4vw,48px)]">
      <div class="flex flex-wrap items-end justify-between gap-x-12 gap-y-6">
        <div class="flex min-w-0 flex-[1_1_420px] flex-col gap-4">
          <p class="max-w-[620px] text-lead text-pretty text-muted">{{ copy.sub }}</p>
          <ul class="flex flex-wrap gap-x-[18px] gap-y-2 font-mono text-xs text-muted">
            <li v-for="chip in copy.chips" :key="chip" class="flex items-center gap-1.5">
              <svg
                viewBox="0 0 24 24"
                class="size-3.5 shrink-0 text-primary"
                fill="none"
                stroke="currentColor"
                stroke-width="2.6"
                stroke-linecap="round"
                stroke-linejoin="round"
                aria-hidden="true"
              >
                <path d="M5 12l4 4 10-10" /></svg
              >{{ chip }}
            </li>
          </ul>
        </div>
        <div class="flex max-w-full flex-none flex-wrap gap-2.5">
          <a class="btn btn-primary h-12 px-5 text-[15px]" :href="site.loginUrl">{{
            copy.primaryCta
          }}</a>
          <a class="btn btn-outline h-12 px-5 text-[15px]" href="#query">{{ copy.secondaryCta }}</a>
        </div>
      </div>
      <PausableStage>
        <template #caption>
          <p data-caption class="truncate font-mono text-xs text-muted">{{ copy.caption }}</p>
        </template>
        <HeroFigure :copy="hero" />
      </PausableStage>
    </div>
  </section>
</template>
