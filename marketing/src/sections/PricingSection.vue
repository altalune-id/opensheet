<script setup lang="ts">
import type { SiteCopy } from "../content";

defineProps<{ copy: SiteCopy["pricing"] }>();
</script>

<template>
  <section id="pricing" :aria-label="copy.tag" class="border-b border-base-300 bg-base-200">
    <div class="mx-auto flex max-w-6xl flex-wrap items-center gap-x-4 gap-y-2 px-4 py-7 md:px-8">
      <span
        class="inline-flex h-[26px] items-center rounded-[4px] bg-accent px-2.5 font-mono text-xs font-semibold text-accent-content"
        >{{ copy.tag }}</span
      >
      <p class="text-lg font-medium tracking-[-0.01em]">{{ copy.body }}</p>
    </div>
  </section>
</template>
