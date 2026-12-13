<script setup lang="ts">
import type { SiteCopy } from "../content";
import FetchMini from "../mocks/FetchMini.vue";
import PickerMini from "../mocks/PickerMini.vue";
import PublishCard from "../mocks/PublishCard.vue";
import { mockProps } from "../mocks/mockProps";
import PausableStage from "../components/PausableStage.vue";
import PlugInStory from "../components/PlugInStory.vue";
import Eyebrow from "./Eyebrow.vue";

const props = defineProps<{ copy: SiteCopy["plugIn"]; mocks: SiteCopy["mocks"] }>();

const m = mockProps(props.mocks);
</script>

<template>
  <section id="how-it-works" class="border-t border-base-300 bg-base-200">
    <div class="mx-auto max-w-6xl px-4 py-[clamp(4rem,8vw,7rem)] md:px-8">
      <PausableStage bar-class="flex-wrap items-end gap-x-8 gap-y-4 mb-[clamp(32px,4vw,48px)]">
        <template #caption>
          <div class="flex max-w-[720px] flex-col gap-3.5">
            <Eyebrow>{{ copy.eyebrow }}</Eyebrow>
            <h2 class="font-display text-display-2 font-semibold text-balance">{{ copy.title }}</h2>
          </div>
        </template>
        <PlugInStory :steps="copy.steps">
          <template #step-visual-1="{ active }"
            ><PickerMini :copy="m.picker" :active="active"
          /></template>
          <template #step-visual-2="{ active }"
            ><PublishCard :copy="m.publish" :active="active"
          /></template>
          <template #step-visual-3="{ active }"
            ><FetchMini :copy="m.fetch" :active="active"
          /></template>
        </PlugInStory>
      </PausableStage>
    </div>
  </section>
</template>
