<script setup lang="ts">
import { computed, shallowRef, useTemplateRef } from "vue";
import { useInView } from "../shared/composables/useInView";
import { useReducedMotion } from "../shared/composables/useReducedMotion";
import { type Cue, useTimeline } from "../shared/composables/useTimeline";
import { keyPrefix } from "./demo";
import JsonCard from "./JsonCard.vue";
import SheetGrid from "./SheetGrid.vue";

const props = defineProps<{
  copy: {
    columns: readonly string[];
    rows: readonly (readonly string[])[];
    cycle: number[];
    requests: string[];
    status: string;
    scopes: string[];
    alt: string;
  };
}>();

const PHASE_MS = 1500;
const PHASES = 4;
const FIRST = PHASES - 1;

const tick = shallowRef(FIRST);
const total = computed(() => props.copy.cycle.length * PHASES);
const slot = computed(() => Math.floor(tick.value / PHASES));
const phase = computed(() => tick.value % PHASES);
const prevSlot = computed(
  () => (slot.value + props.copy.cycle.length - 1) % props.copy.cycle.length,
);
const ringRow = computed(() => props.copy.cycle[slot.value]!);
const shownSlot = computed(() => (phase.value >= 2 ? slot.value : prevSlot.value));
const request = computed(() => props.copy.requests[shownSlot.value]!);
const bodyRow = computed(() => props.copy.cycle[shownSlot.value]!);
const body = computed(() => {
  const row = props.copy.rows[bodyRow.value]!;
  return Object.fromEntries(props.copy.columns.map((c, i) => [c, row[i]!]));
});

const root = useTemplateRef<HTMLElement>("root");
const inView = useInView(root);
const reduced = useReducedMotion();

const loop = computed<Cue[]>(() =>
  Array.from({ length: total.value - 1 }, (_, k) => ({
    at: (k + 1) * PHASE_MS,
    run: () => (tick.value = (FIRST + k + 1) % total.value),
  })),
);

const { running } = useTimeline({
  loop: loop.value,
  loopMs: total.value * PHASE_MS,
  inView,
  reduced,
  onReset: () => (tick.value = FIRST),
});
</script>

<template>
  <div ref="root" role="img" :aria-label="copy.alt" :class="running && 'is-live'">
    <div
      aria-hidden="true"
      class="grid items-stretch gap-4 min-[900px]:grid-cols-[minmax(0,1.2fr)_minmax(0,1fr)]"
    >
      <SheetGrid
        :columns="copy.columns"
        :rows="copy.rows"
        :selected="ringRow"
        class="self-start shadow-card"
      />
      <JsonCard
        :request="request"
        :body="body"
        :status="copy.status"
        :prefix="keyPrefix"
        :scopes="copy.scopes"
        :scope-shown="phase >= 1"
        :status-shown="phase === 3"
        :highlight="phase === 2"
      />
    </div>
  </div>
</template>
