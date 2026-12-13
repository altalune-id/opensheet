<script lang="ts">
export function shortUrl(line: string): string {
  const [, method = "", url = line] = line.match(/^([A-Z]+ )?(.*)$/) ?? [];
  const path = url.replace(/^https?:\/\/[^/]+/, "");
  const parts = path.split("/").filter(Boolean);
  if (parts.length <= 2) return line;
  return `${method}…/${parts.slice(-2).join("/")}`;
}
</script>

<script setup lang="ts">
import { computed } from "vue";

const props = defineProps<{ url: string }>();

const short = computed(() => shortUrl(props.url));
</script>

<template>
  <span data-url-line class="flex h-6 min-w-0 items-center overflow-hidden whitespace-nowrap">
    <span data-short class="min-w-0 truncate sm:hidden">{{ short }}</span>
    <span data-full class="hidden min-w-0 truncate sm:inline">{{ url }}</span>
  </span>
</template>
