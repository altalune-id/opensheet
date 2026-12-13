<script setup lang="ts">
import { computed } from "vue";

const props = withDefaults(
  defineProps<{
    copy: { request: string; status: string; row: Record<string, string> };
    active?: boolean;
  }>(),
  { active: true },
);

const method = computed(() => props.copy.request.split(" ")[0]);
const path = computed(() => props.copy.request.slice(method.value!.length + 1));
const fields = computed(() => Object.entries(props.copy.row).slice(0, 2));
</script>

<template>
  <div
    aria-hidden="true"
    data-fetch
    class="mt-auto flex flex-col gap-1.5 rounded-box bg-neutral p-3.5 font-mono text-xs leading-5 text-neutral-content"
  >
    <span class="flex gap-2 overflow-hidden whitespace-nowrap">
      <span class="text-code-key">{{ method }}</span>
      <span class="truncate text-code-num">{{ path }}</span>
      <span
        data-status
        class="ml-auto rounded-[4px] bg-panel-ok px-1.5 text-panel-ok-content transition-opacity duration-400"
        :class="!active && 'opacity-55'"
        >{{ copy.status }}</span
      >
    </span>
    <span data-row class="text-code-muted"
      >[{
      <template v-for="([key, value], i) in fields" :key="key"
        ><span class="text-code-key">"{{ key }}"</span>:
        <span class="text-code-str">"{{ value }}"</span
        >{{ i < fields.length - 1 ? ", " : ", …" }}</template
      ></span
    >
  </div>
</template>
