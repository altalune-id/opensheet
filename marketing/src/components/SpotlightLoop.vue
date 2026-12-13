<script setup lang="ts">
import { computed, type Ref, shallowRef, useTemplateRef } from "vue";
import { useInView } from "../shared/composables/useInView";
import { useReducedMotion } from "../shared/composables/useReducedMotion";
import { useTimeline } from "../shared/composables/useTimeline";

const props = withDefaults(
  defineProps<{ count: number; intervalMs?: number; frozen?: number; tag?: string }>(),
  { intervalMs: 3000, frozen: undefined, tag: "div" },
);

defineSlots<{ default(props: { index: number; active: boolean }): unknown }>();

const root = useTemplateRef<HTMLElement>("root");
const inView = useInView(root);
const reduced = useReducedMotion();
const step = shallowRef(0);
const active = computed(() => props.frozen ?? step.value);

useTimeline({
  loop: Array.from({ length: Math.max(0, props.count - 1) }, (_, i) => ({
    at: (i + 1) * props.intervalMs,
    run: () => (step.value = i + 1),
  })),
  loopMs: props.count * props.intervalMs,
  inView: computed(() => inView.value && props.frozen === undefined && props.count > 1),
  reduced,
  onReset: () => (step.value = 0),
});

defineExpose({ active: active as Readonly<Ref<number>> });
</script>

<template>
  <component :is="tag" ref="root">
    <template v-for="index in count" :key="index">
      <slot :index="index - 1" :active="reduced || active === index - 1" />
    </template>
  </component>
</template>
