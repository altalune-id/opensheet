<script setup lang="ts">
import type { SiteCopy } from "../content";
import { mockProps } from "../mocks/mockProps";
import PausableStage from "../components/PausableStage.vue";
import WriteRowMock from "../mocks/WriteRowMock.vue";
import Eyebrow from "./Eyebrow.vue";

const props = defineProps<{ copy: SiteCopy["writes"]; mocks: SiteCopy["mocks"] }>();

const m = mockProps(props.mocks);
</script>

<template>
  <section id="writes" class="border-t border-base-300 bg-base-200">
    <div
      class="mx-auto grid max-w-6xl grid-cols-[repeat(auto-fit,minmax(min(100%,440px),1fr))] items-center gap-x-[clamp(32px,5vw,72px)] gap-y-10 px-4 py-[clamp(4rem,8vw,7rem)] md:px-8"
    >
      <div class="flex min-w-0 flex-col gap-3.5">
        <Eyebrow>{{ copy.eyebrow }}</Eyebrow>
        <h2 class="font-display text-display-2 font-semibold text-balance">{{ copy.title }}</h2>
        <p class="text-lg leading-[1.6] text-pretty text-muted">{{ copy.body }}</p>
        <p class="text-[15px] leading-[1.55] text-pretty text-muted">{{ copy.deletes }}</p>
      </div>
      <PausableStage bar-class="items-center gap-3 mb-3">
        <WriteRowMock v-bind="m.write" />
      </PausableStage>
    </div>
  </section>
</template>
