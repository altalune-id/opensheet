<script setup lang="ts">
import type { SiteCopy } from "../content";
import PausableStage from "../components/PausableStage.vue";
import CachePurgeMock from "../mocks/CachePurgeMock.vue";
import KeyForm from "../mocks/KeyForm.vue";
import { mockProps } from "../mocks/mockProps";
import Eyebrow from "./Eyebrow.vue";

const props = defineProps<{
  keys: SiteCopy["keys"];
  caching: SiteCopy["caching"];
  mocks: SiteCopy["mocks"];
}>();

const m = mockProps(props.mocks);
</script>

<template>
  <section id="control" class="border-t border-base-300">
    <div
      class="mx-auto grid max-w-6xl grid-cols-[repeat(auto-fit,minmax(min(100%,440px),1fr))] gap-x-[clamp(32px,4vw,56px)] gap-y-[clamp(48px,5vw,64px)] px-4 py-[clamp(4rem,8vw,7rem)] md:px-8"
    >
      <div id="keys" class="flex min-w-0 flex-col gap-7">
        <div class="flex flex-col gap-3.5">
          <Eyebrow>{{ keys.eyebrow }}</Eyebrow>
          <h2 class="font-display text-display-3 font-semibold text-balance">{{ keys.title }}</h2>
          <p class="text-[17px] leading-[1.6] text-pretty text-muted">{{ keys.body }}</p>
        </div>
        <KeyForm v-bind="m.key" class="mt-auto" />
      </div>
      <div id="caching" class="flex min-w-0 flex-col gap-7">
        <div class="flex flex-col gap-3.5">
          <Eyebrow>{{ caching.eyebrow }}</Eyebrow>
          <h2 class="font-display text-display-3 font-semibold text-balance">
            {{ caching.title }}
          </h2>
          <p class="text-[17px] leading-[1.6] text-pretty text-muted">{{ caching.body }}</p>
        </div>
        <PausableStage class="mt-auto" bar-class="items-center gap-3 mb-2.5">
          <CachePurgeMock :copy="m.cache" />
        </PausableStage>
      </div>
    </div>
  </section>
</template>
