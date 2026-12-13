<script setup lang="ts">
withDefaults(defineProps<{ copy: { tab: string; writable: string }; active?: boolean }>(), {
  active: true,
});
</script>

<template>
  <div
    aria-hidden="true"
    class="mt-auto flex flex-col gap-2.5 rounded-box border border-base-300 bg-(--card) p-3.5 text-sm"
  >
    <span class="flex items-center justify-between gap-2">
      <span class="font-mono font-medium">{{ copy.tab }}</span>
      <span
        data-writable
        class="inline-flex h-6 items-center rounded-[4px] bg-primary/14 px-2 text-xs font-semibold text-primary transition-opacity duration-400"
        :class="!active && 'opacity-55'"
        >{{ copy.writable }}</span
      >
    </span>
    <span
      class="flex h-10 items-center overflow-hidden rounded-field border border-base-300 px-2.5 font-mono text-[13px] whitespace-nowrap text-muted"
      >…/sheets/<span class="text-base-content">{{ copy.tab }}</span></span
    >
  </div>
</template>
