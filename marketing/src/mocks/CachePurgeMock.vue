<script setup lang="ts">
import { computed, shallowRef, useTemplateRef } from "vue";
import { useInView } from "../shared/composables/useInView";
import { useReducedMotion } from "../shared/composables/useReducedMotion";
import { type Cue, useTimeline } from "../shared/composables/useTimeline";
import { tab } from "./demo";

defineProps<{
  copy: { purge: string; fromCache: string; fromGoogle: string; ttl: string; alt: string };
}>();

const TICK_MS = 1200;
const TICKS = 5;
const PRESS = 2;
const FINAL = 3;

const tick = shallowRef(FINAL);
const fresh = computed(() => tick.value > PRESS);

const root = useTemplateRef<HTMLElement>("root");
const inView = useInView(root);
const reduced = useReducedMotion();

const loop: Cue[] = Array.from({ length: TICKS }, (_, k) => ({
  at: k * TICK_MS,
  run: () => (tick.value = k),
}));

const { running } = useTimeline({
  loop,
  loopMs: TICKS * TICK_MS,
  inView,
  reduced,
  onReset: () => (tick.value = FINAL),
});
</script>

<template>
  <div ref="root" role="img" :aria-label="copy.alt" :class="running && 'is-live'">
    <div
      aria-hidden="true"
      class="flex flex-col gap-3.5 rounded-box border border-base-300 bg-(--card) p-[18px] shadow-card"
    >
      <span class="flex items-center justify-between gap-2.5">
        <span class="font-mono text-sm font-medium">{{ tab }}</span>
        <span class="font-mono text-xs text-muted">{{ copy.ttl }}</span>
      </span>
      <span class="flex flex-wrap items-center justify-between gap-2.5">
        <span
          data-source
          class="inline-flex h-[30px] items-center gap-2 rounded-full px-3 text-[13px] font-semibold transition-colors duration-400"
          :class="fresh ? 'bg-accent text-accent-content' : 'bg-primary/14 text-primary'"
          ><span class="size-[7px] rounded-full bg-current"></span
          >{{ fresh ? copy.fromGoogle : copy.fromCache }}</span
        >
        <span
          data-purge
          class="inline-flex h-9 items-center rounded-field border border-base-content px-3.5 text-sm font-semibold transition-[scale,background-color] duration-150"
          :class="tick === PRESS && 'scale-95 bg-base-200'"
          >{{ copy.purge }}</span
        >
      </span>
    </div>
  </div>
</template>
