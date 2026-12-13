<script setup lang="ts">
import { computed, shallowRef, useTemplateRef } from "vue";
import { useInView } from "../shared/composables/useInView";
import { useReducedMotion } from "../shared/composables/useReducedMotion";
import { type Cue, useTimeline } from "../shared/composables/useTimeline";
import { tab } from "./demo";
import SheetGrid from "./SheetGrid.vue";
import { shortUrl } from "./UrlLine.vue";

const props = defineProps<{
  copy: {
    fields: { label: string; value: string }[];
    submit: string;
    status: string;
    writable: string;
    request: string;
    idempotency: string;
    alt: string;
  };
  columns: readonly string[];
  rows: readonly (readonly string[])[];
  newRow: readonly string[];
}>();

const TICK_MS = 700;
const TICKS = 12;
const FINAL = TICKS - 1;

const tick = shallowRef(FINAL);
const fields = computed(() => props.copy.fields.length);
const press = computed(() => fields.value + 1);

const root = useTemplateRef<HTMLElement>("root");
const inView = useInView(root);
const reduced = useReducedMotion();

const loop: Cue[] = Array.from({ length: TICKS - 1 }, (_, k) => ({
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

const [method, path] = shortUrl(props.copy.request).split(" ");
const [keyName, keyValue] = props.copy.idempotency.split(": ");
</script>

<template>
  <div
    ref="root"
    role="img"
    :aria-label="copy.alt"
    class="@container"
    :class="running && 'is-live'"
  >
    <div
      aria-hidden="true"
      class="grid items-start gap-3 @min-[500px]:grid-cols-[minmax(0,5fr)_minmax(0,7fr)]"
    >
      <div
        class="flex flex-col gap-2.5 rounded-box border border-base-300 bg-(--card) p-4 shadow-card"
      >
        <span class="flex items-center justify-between gap-2">
          <span class="font-mono text-sm font-medium">{{ tab }}</span>
          <span
            class="inline-flex h-[22px] items-center rounded-[4px] bg-primary/14 px-2 text-xs font-semibold text-primary"
            >{{ copy.writable }}</span
          >
        </span>
        <span
          v-for="(field, i) in copy.fields"
          :key="field.label"
          class="flex flex-col gap-1 text-xs text-muted"
        >
          {{ field.label }}
          <span
            data-field
            class="flex h-9 items-center rounded-field border bg-base-100 px-2.5 font-mono text-[13px] text-base-content transition-colors duration-300"
            :class="tick === i + 1 ? 'border-primary' : 'border-base-300'"
            >{{ tick >= i + 1 ? field.value : "\u00a0" }}</span
          >
        </span>
        <span
          data-submit
          class="mt-1 flex h-[38px] items-center justify-center rounded-field bg-primary text-sm font-semibold text-primary-content transition-[scale,filter] duration-150"
          :class="tick === press && 'scale-96 brightness-85'"
          >{{ copy.submit }}</span
        >
      </div>
      <div class="flex min-w-0 flex-col gap-3">
        <div
          class="rounded-box border border-panel-line bg-neutral px-3.5 py-3 font-mono text-xs leading-5 text-neutral-content"
        >
          <span class="flex items-center gap-2 overflow-hidden whitespace-nowrap">
            <span class="text-code-key">{{ method }}</span>
            <span data-request class="min-w-0 flex-1 truncate text-code-num">{{ path }}</span>
            <span
              data-status
              class="pop shrink-0 rounded-[4px] bg-panel-ok px-1.5 font-semibold text-panel-ok-content"
              :class="tick >= press + 2 && 'is-shown'"
              >{{ copy.status }}</span
            >
          </span>
          <span class="block truncate text-code-muted"
            >{{ keyName }}: <span class="text-code-str">{{ keyValue }}</span></span
          >
        </div>
        <SheetGrid
          size="sm"
          :columns="columns"
          :rows="rows"
          :new-row="newRow"
          :inserted="tick >= press + 1"
        />
      </div>
    </div>
  </div>
</template>
