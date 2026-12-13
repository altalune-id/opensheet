<script setup lang="ts">
import type { SiteCopy } from "../content";
import { site } from "../site";

defineProps<{ copy: SiteCopy["finalCta"]; pricing: SiteCopy["pricing"] }>();
</script>

<template>
  <section id="get-started" class="px-4 pb-[clamp(4rem,8vw,7rem)] md:px-8">
    <div
      class="mx-auto flex max-w-6xl flex-wrap items-center justify-between gap-x-12 gap-y-7 rounded-[12px] bg-primary px-[clamp(20px,5vw,64px)] py-[clamp(40px,6vw,80px)] text-primary-content"
    >
      <h2
        class="max-w-[640px] min-w-0 flex-[1_1_420px] font-display text-[clamp(34px,4.4vw,60px)] leading-[1.02] font-semibold tracking-[-0.04em] text-balance"
      >
        {{ copy.title }}
      </h2>
      <div class="flex flex-col items-start gap-2.5">
        <a class="btn btn-accent h-[52px] px-6 text-base" :href="site.loginUrl">{{ copy.cta }}</a>
        <p class="text-sm">{{ pricing.body }}</p>
      </div>
    </div>
  </section>
</template>
