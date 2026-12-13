<script lang="ts">
export const CHAR_MS = 15;
export const STEP_MS = 6000;
</script>

<script setup lang="ts">
import { computed, shallowRef, useId, useTemplateRef } from "vue";
import SheetGrid from "../mocks/SheetGrid.vue";
import UrlLine from "../mocks/UrlLine.vue";
import { rowObject } from "../mocks/demo";
import { useInView } from "../shared/composables/useInView";
import { useReducedMotion } from "../shared/composables/useReducedMotion";
import { type Cue, useTimeline } from "../shared/composables/useTimeline";
import { highlight, type TokenKind } from "./highlight";
import PausableStage from "./PausableStage.vue";

interface Preset {
  label: string;
  query: string;
  matched: number[];
  expected: number[];
  link?: string;
}

const props = defineProps<{
  copy: {
    base: string;
    auth: string;
    presets: Preset[];
    presetLabel: string;
    operatorsLabel: string;
    operators: string[];
    note: string;
    alt: string;
  };
  columns: readonly string[];
  rows: readonly (readonly string[])[];
}>();

const uid = useId();
const root = useTemplateRef<HTMLElement>("root");
const inView = useInView(root);
const reduced = useReducedMotion();
const selected = shallowRef(0);
const shown = shallowRef(0);
const typing = shallowRef(false);
const pinned = shallowRef(false);

const preset = computed(() => props.copy.presets[selected.value]!);
const result = computed(() => props.copy.presets[shown.value]!);
const lines = computed(() =>
  result.value.expected.map(
    (i, k, all) =>
      JSON.stringify(rowObject(i))
        .replace(/,"/g, ', "')
        .replace(/":"/g, '": "')
        .replace(/^\{/, "{ ")
        .replace(/\}$/, " }") + (k < all.length - 1 ? "," : ""),
  ),
);
const tokenClass: Record<TokenKind, string> = {
  key: "text-code-key",
  str: "text-code-str",
  url: "text-code-num",
  muted: "text-code-muted",
  plain: "text-code-muted",
};
const tokens = computed(() => lines.value.map((line) => highlight(line, "json")[0] ?? []));
const activeOp = computed(() => {
  const where = new URLSearchParams(preset.value.query.slice(1)).get("where") ?? "";
  return where.split(":")[1]?.split(".").at(-1);
});
const noteParts = computed(() => props.copy.note.split(/(num\.|date\.)/));
const typeStyle = computed(() => {
  const n = preset.value.query.length;
  return { "--n": n, "--dur": `${n * CHAR_MS}ms` };
});

function show(index: number) {
  selected.value = index;
  typing.value = true;
}

function settle(index: number) {
  shown.value = index;
  typing.value = false;
}

const loop: Cue[] = props.copy.presets.flatMap((p, i) => [
  { at: i * STEP_MS, run: () => show(i) },
  { at: i * STEP_MS + p.query.length * CHAR_MS + 100, run: () => settle(i) },
]);

useTimeline({
  loop,
  loopMs: STEP_MS * props.copy.presets.length,
  inView: computed(() => inView.value && !pinned.value),
  reduced,
  onReset: () => settle(selected.value),
});

function choose(index: number) {
  pinned.value = true;
  selected.value = index;
  settle(index);
}

const moves: Record<string, (i: number, n: number) => number> = {
  ArrowDown: (i, n) => (i + 1) % n,
  ArrowRight: (i, n) => (i + 1) % n,
  ArrowUp: (i, n) => (i + n - 1) % n,
  ArrowLeft: (i, n) => (i + n - 1) % n,
  Home: () => 0,
  End: (_, n) => n - 1,
};

function onKey(event: KeyboardEvent, index: number) {
  const move = moves[event.key];
  if (!move) return;
  event.preventDefault();
  const next = move(index, props.copy.presets.length);
  choose(next);
  root.value?.querySelectorAll<HTMLElement>('[role="radio"]')[next]?.focus();
}
</script>

<template>
  <div
    ref="root"
    role="group"
    :aria-label="copy.alt"
    class="grid items-start gap-x-[clamp(24px,3vw,40px)] gap-y-6 lg:grid-cols-[minmax(0,4fr)_minmax(0,7fr)]"
  >
    <div class="flex min-w-0 flex-col gap-6">
      <PausableStage bar-class="items-center gap-3 mb-2.5">
        <template #caption>
          <p
            :id="`${uid}-presets`"
            class="font-mono text-xs tracking-[0.06em] text-muted uppercase"
          >
            {{ copy.presetLabel }}
          </p>
        </template>
        <div role="radiogroup" :aria-labelledby="`${uid}-presets`" class="flex flex-col gap-2">
          <button
            v-for="(p, i) in copy.presets"
            :key="p.label"
            type="button"
            role="radio"
            :aria-checked="i === selected"
            :tabindex="i === selected ? 0 : -1"
            class="flex min-h-[52px] cursor-pointer items-center gap-3 rounded-box border px-3.5 py-2.5 text-left text-[15px] font-medium transition-colors duration-300 hover:border-primary focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
            :class="i === selected ? 'border-primary bg-primary/7' : 'border-base-300 bg-base-100'"
            @click="choose(i)"
            @keydown="onKey($event, i)"
          >
            <span
              class="size-4 shrink-0 rounded-full border-2 shadow-[inset_0_0_0_3px_var(--color-base-100)]"
              :class="
                i === selected
                  ? 'border-primary bg-primary'
                  : 'border-[var(--color-muted)] bg-base-100'
              "
            ></span
            >{{ p.label }}
          </button>
        </div>
      </PausableStage>
      <div class="flex flex-col gap-2.5">
        <p class="font-mono text-xs tracking-[0.06em] text-muted uppercase">
          {{ copy.operatorsLabel }}
        </p>
        <ul class="flex flex-wrap gap-1.5">
          <li
            v-for="op in copy.operators"
            :key="op"
            data-op
            class="inline-flex h-7 items-center rounded-[4px] border px-[9px] font-mono text-[13px] transition-colors duration-300"
            :class="
              op === activeOp ? 'border-primary bg-primary/12' : 'border-base-300 bg-base-100'
            "
          >
            {{ op }}
          </li>
        </ul>
        <p data-note class="mt-1 text-sm leading-[1.55] text-pretty text-muted">
          <template v-for="(part, i) in noteParts" :key="i"
            ><code v-if="i % 2" class="font-mono">{{ part }}</code
            ><template v-else>{{ part }}</template></template
          >
        </p>
      </div>
    </div>
    <div class="flex min-w-0 flex-col gap-3">
      <div
        data-request-bar
        class="rounded-box border border-panel-line bg-neutral px-3.5 py-3 font-mono text-[13px] leading-[22px] text-neutral-content"
      >
        <p class="flex gap-2">
          <span class="text-code-key">GET</span
          ><span class="min-w-0 text-code-num"><UrlLine :url="copy.base" /></span>
        </p>
        <div
          data-scroll
          tabindex="0"
          :aria-label="`GET ${copy.base}${preset.query}`"
          class="overflow-x-auto whitespace-nowrap focus-visible:outline-2 focus-visible:outline-accent"
          :class="typing && 'is-typing'"
        >
          <p class="flex min-h-[22px] items-center text-code-str">
            <span :key="selected" class="type-line" :style="typeStyle">{{ preset.query }}</span
            ><span
              v-if="typing"
              aria-hidden="true"
              class="motion-cursor ml-px inline-block h-4 w-2 bg-code-str"
            ></span>
          </p>
          <p class="text-code-muted">{{ copy.auth }}</p>
        </div>
      </div>
      <SheetGrid
        aria-hidden="true"
        size="md"
        :columns="columns"
        :rows="rows"
        :matched="typing ? undefined : result.matched"
      />
      <div
        data-response
        class="rounded-box border border-panel-line bg-neutral px-3.5 py-3 font-mono text-[13px] leading-[21px] text-neutral-content transition-opacity duration-350"
        :class="typing && 'opacity-55'"
      >
        <p class="flex items-center gap-2 text-code-muted">
          HTTP/1.1
          <span class="rounded-[4px] bg-panel-ok px-1.5 font-semibold text-panel-ok-content"
            >200</span
          >
        </p>
        <p
          v-if="result.link && !typing"
          data-extra
          tabindex="0"
          class="overflow-x-auto whitespace-nowrap text-code-muted"
        >
          Link: <span class="text-code-num">{{ result.link.replace(/; rel="next"$/, "") }}</span>;
          rel="next"
        </p>
        <pre
          tabindex="0"
          class="m-0 mt-2 overflow-x-auto font-mono"
        ><span data-json><span class="block text-code-muted">[</span><span v-for="(line, i) in tokens" :key="i" class="block pl-4 whitespace-pre"><span v-for="(t, j) in line" :key="j" :class="tokenClass[t.kind]">{{ t.text }}</span></span><span class="block text-code-muted">]</span></span></pre>
      </div>
    </div>
  </div>
</template>
