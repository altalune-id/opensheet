<script setup lang="ts">
withDefaults(defineProps<{ prefix: string; scopes: string[]; scopeShown?: boolean }>(), {
  scopeShown: true,
});
</script>

<template>
  <span class="inline-flex flex-wrap items-center gap-x-2 gap-y-1.5">
    <span class="rounded-[4px] border border-panel-edge px-1.5 text-neutral-content"
      >{{ prefix }}••••</span
    >
    <span
      v-for="scope in scopes"
      :key="scope"
      data-scope
      class="pop rounded-[4px] bg-code-str/16 px-1.5 text-code-str"
      :class="scopeShown && 'is-shown'"
      >{{ scope }}</span
    >
  </span>
</template>
