<script setup lang="ts">
import { computed } from "vue";

const props = withDefaults(
  defineProps<{
    columns: readonly string[];
    rows: readonly (readonly string[])[];
    size?: "lg" | "md" | "sm";
    selected?: number;
    matched?: number[];
    newRow?: readonly string[];
    inserted?: boolean;
  }>(),
  { size: "lg", selected: undefined, matched: undefined, newRow: undefined },
);

const small = computed(() => props.size === "sm");
const letters = computed(() => props.columns.map((_, i) => String.fromCharCode(65 + i)));
const template = computed(() =>
  small.value
    ? "28px minmax(46px, .8fr) minmax(96px, 1.6fr) minmax(60px, 1fr) minmax(52px, .6fr)"
    : "32px minmax(52px, .8fr) minmax(108px, 1.6fr) minmax(68px, 1fr) minmax(60px, .7fr)",
);
const rowHeight = computed(() => ({ lg: "h-9", md: "h-[34px]", sm: "h-[30px]" })[props.size]);
const rownum = computed(() =>
  small.value
    ? "grid h-full place-items-center border-r border-base-300 bg-base-200 text-[10px] text-muted"
    : "grid h-full place-items-center border-r border-base-300 bg-base-200 text-[11px] font-normal text-muted",
);
const cell = computed(() =>
  small.value
    ? "flex h-full min-w-0 items-center truncate px-2"
    : "flex h-full min-w-0 items-center truncate px-2.5 [&:not(:nth-child(2))]:border-l [&:not(:nth-child(2))]:border-base-300",
);

function rowClass(index: number): (string | false)[] {
  return [
    index === props.selected && "is-selected",
    !!props.matched && "playground-row",
    !!props.matched?.includes(index) && "is-match",
  ];
}
</script>

<template>
  <div
    class="grid overflow-hidden rounded-box border border-base-300 bg-(--card) font-mono"
    :class="small ? 'text-xs' : 'text-[13px]'"
    :style="{ gridTemplateColumns: template }"
  >
    <div
      v-if="!small"
      data-letters
      class="col-span-full grid h-[26px] grid-cols-subgrid items-center bg-base-200 text-center text-[11px] text-muted"
    >
      <span></span>
      <span v-for="letter in letters" :key="letter" data-letter>{{ letter }}</span>
    </div>
    <div
      data-header
      class="col-span-full grid grid-cols-subgrid items-center border-t border-base-300"
      :class="[rowHeight, !small && 'font-semibold', small && 'first:border-t-0']"
    >
      <span data-rownum :class="rownum">1</span>
      <span v-for="column in columns" :key="column" :class="cell">{{ column }}</span>
    </div>
    <div
      v-for="(row, i) in rows"
      :key="row[0]"
      class="sheet-row relative col-span-full grid grid-cols-subgrid items-center border-t border-base-300"
      :class="[rowHeight, ...rowClass(i)]"
    >
      <span data-rownum :class="rownum">{{ i + 2 }}</span>
      <span v-for="(value, j) in row" :key="j" :class="cell">{{ value }}</span>
    </div>
    <div
      v-if="newRow"
      class="new-row col-span-full grid grid-cols-subgrid items-center border-t border-base-300"
      :class="[rowHeight, inserted && 'is-inserted']"
    >
      <span data-rownum :class="rownum">{{ rows.length + 2 }}</span>
      <span v-for="(value, j) in newRow" :key="j" :class="cell">{{ value }}</span>
    </div>
  </div>
</template>
