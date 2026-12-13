<script setup lang="ts">
defineProps<{
  copy: { files: { name: string; picked: boolean }[]; access: string; alt: string };
}>();
</script>

<template>
  <div role="img" :aria-label="copy.alt" class="min-w-0">
    <div
      aria-hidden="true"
      class="flex flex-col rounded-box border border-base-300 bg-base-100 p-2"
    >
      <span
        v-for="(file, i) in copy.files"
        :key="file.name"
        class="flex min-h-[52px] items-center gap-3 px-3 py-2"
        :class="[
          file.picked
            ? 'rounded-field bg-(--row-hl) shadow-[inset_0_0_0_2px_var(--color-primary)]'
            : 'text-muted',
          !file.picked && i > 0 && !copy.files[i - 1]!.picked && 'border-t border-base-300',
        ]"
      >
        <span
          v-if="file.picked"
          aria-checked="true"
          class="grid size-[18px] shrink-0 place-items-center rounded-[4px] bg-primary text-primary-content"
          ><svg
            viewBox="0 0 24 24"
            class="size-3"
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
          class="size-[18px] shrink-0 rounded-[4px] border-[1.5px] border-[var(--color-muted)]"
        ></span>
        <span
          class="h-5 w-4 shrink-0 rounded-[3px]"
          :class="file.picked ? 'bg-[oklch(60%_0.13_150)]' : 'bg-base-300'"
        ></span>
        <span class="min-w-0" :class="file.picked && 'font-medium'">{{ file.name }}</span>
        <span v-if="file.picked" class="ml-auto text-xs whitespace-nowrap text-primary">{{
          copy.access
        }}</span>
      </span>
    </div>
  </div>
</template>
