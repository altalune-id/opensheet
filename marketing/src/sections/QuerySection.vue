<script setup lang="ts">
import QueryPlayground from "../components/QueryPlayground.vue";
import type { SiteCopy } from "../content";
import { columns, rows } from "../mocks/demo";
import Eyebrow from "./Eyebrow.vue";

defineProps<{ copy: SiteCopy["query"]; mocks: SiteCopy["mocks"] }>();
</script>

<template>
  <section id="query" class="border-t border-base-300">
    <div
      class="mx-auto flex max-w-6xl flex-col gap-[clamp(32px,4vw,48px)] px-4 py-[clamp(4rem,8vw,7rem)] md:px-8"
    >
      <div class="flex max-w-[720px] flex-col gap-3.5">
        <Eyebrow>{{ copy.eyebrow }}</Eyebrow>
        <h2 class="font-display text-display-2 font-semibold text-balance">{{ copy.title }}</h2>
        <p class="text-lg leading-[1.6] text-pretty text-muted">{{ copy.body }}</p>
      </div>
      <QueryPlayground
        :copy="{
          base: copy.base,
          auth: copy.auth,
          presets: copy.presets,
          presetLabel: copy.presetLabel,
          operatorsLabel: copy.operatorsLabel,
          operators: copy.operators,
          note: copy.note,
          alt: mocks.queryAlt,
        }"
        :columns="[...columns]"
        :rows="rows"
      />
    </div>
  </section>
</template>
