<script setup lang="ts">
import type { SiteCopy } from "../content";
import DriveScopeCard from "../mocks/DriveScopeCard.vue";
import { mockProps } from "../mocks/mockProps";
import Eyebrow from "./Eyebrow.vue";

const props = defineProps<{ copy: SiteCopy["trust"]; mocks: SiteCopy["mocks"] }>();

const m = mockProps(props.mocks);
</script>

<template>
  <section id="trust" data-theme="site-dark" class="bg-neutral text-base-content">
    <div
      class="mx-auto grid max-w-6xl grid-cols-[repeat(auto-fit,minmax(min(100%,420px),1fr))] items-center gap-x-[clamp(32px,5vw,72px)] gap-y-10 px-4 py-[clamp(4rem,8vw,7rem)] md:px-8"
    >
      <div class="flex min-w-0 flex-col gap-3.5">
        <Eyebrow>{{ copy.eyebrow }}</Eyebrow>
        <h2 class="font-display text-display-2 font-semibold text-balance">{{ copy.title }}</h2>
        <p class="text-lg leading-[1.6] text-pretty text-muted">{{ copy.body }}</p>
        <p class="mt-1.5 flex flex-wrap gap-2 font-mono text-[13px]">
          <span
            v-for="scope in copy.scopes"
            :key="scope"
            data-scope-chip
            class="inline-flex h-[30px] items-center rounded-[4px] border border-base-300 px-2.5"
            >{{ scope }}</span
          >
        </p>
      </div>
      <DriveScopeCard :copy="m.drive" />
    </div>
  </section>
</template>
