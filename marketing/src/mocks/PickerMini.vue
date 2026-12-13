<script setup lang="ts">
withDefaults(defineProps<{ copy: { label: string; file: string }; active?: boolean }>(), {
  active: true,
});
</script>

<template>
  <div
    aria-hidden="true"
    class="mt-auto flex flex-col gap-2.5 rounded-box border border-base-300 bg-(--card) p-3.5 text-sm"
  >
    <span
      class="inline-flex h-[34px] items-center gap-2 self-start rounded-field bg-primary px-3 text-[13px] font-semibold text-primary-content"
      >{{ copy.label }}</span
    >
    <span
      data-file
      class="flex h-10 items-center gap-2.5 rounded-field border border-base-300 px-2.5 transition-colors duration-400"
      :class="active ? 'bg-(--row-hl)' : 'bg-transparent'"
    >
      <span class="h-[22px] w-[18px] shrink-0 rounded-[3px] bg-[oklch(55%_0.13_150)]"></span>
      <span class="truncate font-medium">{{ copy.file }}</span>
    </span>
  </div>
</template>
