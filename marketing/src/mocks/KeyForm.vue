<script setup lang="ts">
defineProps<{
  copy: {
    name: string;
    scopes: { id: string; checked: boolean }[];
    shownOnce: string;
    expires: string;
    alt: string;
  };
  prefix: string;
}>();
</script>

<template>
  <div role="img" :aria-label="copy.alt">
    <div
      aria-hidden="true"
      class="flex flex-col gap-3.5 rounded-box border border-base-300 bg-(--card) p-[18px] shadow-card"
    >
      <span
        class="flex h-[38px] items-center rounded-field border border-base-300 bg-base-100 px-3 text-sm font-medium"
        >{{ copy.name }}</span
      >
      <span class="flex flex-wrap gap-x-5 gap-y-2 font-mono text-[13px]">
        <span
          v-for="scope in copy.scopes"
          :key="scope.id"
          data-scope
          class="flex items-center gap-2"
          :class="!scope.checked && 'text-muted'"
        >
          <span
            v-if="scope.checked"
            aria-checked="true"
            class="grid size-4 place-items-center rounded-[4px] bg-primary text-primary-content"
            ><svg
              viewBox="0 0 24 24"
              class="size-[11px]"
              fill="none"
              stroke="currentColor"
              stroke-width="3.5"
              stroke-linecap="round"
              stroke-linejoin="round"
            >
              <path d="M5 12l4 4 10-10" /></svg
          ></span>
          <span
            v-else
            aria-checked="false"
            class="size-4 rounded-[4px] border-[1.5px] border-[var(--color-muted)]"
          ></span
          >{{ scope.id }}
        </span>
      </span>
      <span class="flex flex-wrap items-center gap-x-3 gap-y-2 border-t border-base-300 pt-3.5">
        <span
          class="inline-flex h-8 items-center rounded-field bg-(--row-hl) px-2.5 font-mono text-[13px] shadow-[inset_0_0_0_1px_var(--color-accent)]"
          >{{ prefix }}••••••••</span
        >
        <span class="text-[13px] font-semibold text-base-content">{{ copy.shownOnce }}</span>
        <span class="ml-auto text-[13px] text-muted">{{ copy.expires }}</span>
      </span>
    </div>
  </div>
</template>
