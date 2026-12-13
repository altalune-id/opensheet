<script setup lang="ts">
defineProps<{ items: { q: string; a: string }[] }>();

defineSlots<Record<`item-${number}`, (() => unknown) | undefined>>();
</script>

<template>
  <div class="border-t border-base-300">
    <details
      v-for="(item, i) in items"
      :key="item.q"
      :open="i === 0"
      class="collapse collapse-plus rounded-none border-b border-base-300"
    >
      <summary
        class="collapse-title flex min-h-16 items-center py-4 ps-0 pe-12 text-lg font-medium after:!top-1/2 after:!end-0 after:grid after:size-7 after:-translate-y-1/2 after:place-items-center after:rounded-full after:border after:border-base-300"
      >
        {{ item.q }}
      </summary>
      <div class="collapse-content ps-0 pe-11 leading-[1.65] text-pretty text-muted">
        <slot :name="`item-${i + 1}`">
          <p class="pb-5">{{ item.a }}</p>
        </slot>
      </div>
    </details>
  </div>
</template>
