<script setup lang="ts">
import type { PropType } from "vue";
import SpotlightLoop from "./SpotlightLoop.vue";

interface Step {
  title: string;
  body: string;
}

defineProps({
  steps: {
    type: Array as PropType<Step[]>,
    required: true,
    validator: (value: Step[]) => value.length === 3,
  },
  intervalMs: { type: Number, default: 3000 },
});

defineSlots<{
  "step-visual-1"?(props: { active: boolean }): unknown;
  "step-visual-2"?(props: { active: boolean }): unknown;
  "step-visual-3"?(props: { active: boolean }): unknown;
}>();
</script>

<template>
  <SpotlightLoop
    v-slot="{ index, active }"
    tag="ol"
    :count="steps.length"
    :interval-ms="intervalMs"
    class="grid grid-cols-[repeat(auto-fit,minmax(min(100%,300px),1fr))] gap-4"
  >
    <li
      data-step
      class="flex flex-col gap-5 rounded-box border bg-base-100 p-6 transition-[border-color,box-shadow] duration-400"
      :class="active ? 'border-primary shadow-card' : 'border-base-300'"
    >
      <div class="flex items-baseline gap-3.5">
        <span
          data-num
          class="font-mono text-sm transition-colors duration-400"
          :class="active ? 'text-primary' : 'text-muted'"
          >{{ String(index + 1).padStart(2, "0") }}</span
        >
        <div>
          <h3 class="text-h3 font-semibold tracking-[-0.02em]">{{ steps[index]!.title }}</h3>
          <p class="mt-1.5 text-pretty text-muted">{{ steps[index]!.body }}</p>
        </div>
      </div>
      <slot :name="`step-visual-${index + 1}` as 'step-visual-1'" :active="active" />
    </li>
  </SpotlightLoop>
</template>
