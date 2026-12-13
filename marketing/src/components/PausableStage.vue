<script setup lang="ts">
import { computed, inject } from "vue";
import StagePauseButton from "../shared/components/StagePauseButton.vue";
import { pauseLabelsKey } from "./pauseLabels";

withDefaults(defineProps<{ barClass?: string }>(), { barClass: "items-center gap-3 mb-3" });

defineSlots<{ default(): unknown; caption?(): unknown }>();

const labels = inject(pauseLabelsKey, undefined);
const pause = computed(() => labels?.value);
</script>

<template>
  <div class="flex min-w-0 flex-col">
    <div class="flex min-h-8 justify-between" :class="barClass">
      <div class="min-w-0"><slot name="caption" /></div>
      <StagePauseButton
        v-if="pause"
        class="shrink-0"
        :pause-label="pause.pauseLabel"
        :play-label="pause.playLabel"
      />
    </div>
    <slot />
  </div>
</template>
