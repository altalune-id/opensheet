<script setup lang="ts">
import { computed, shallowRef, useTemplateRef } from "vue";
import { useInView } from "../shared/composables/useInView";
import { useReducedMotion } from "../shared/composables/useReducedMotion";
import { useTimeline } from "../shared/composables/useTimeline";

const props = withDefaults(
  defineProps<{ phrases: string[]; intervalMs?: number; highlight?: boolean }>(),
  {
    intervalMs: 2800,
    highlight: true,
  },
);

const root = useTemplateRef<HTMLElement>("root");
const inView = useInView(root);
const reduced = useReducedMotion();
const active = shallowRef(0);

useTimeline({
  loop: props.phrases.slice(1).map((_, i) => ({
    at: (i + 1) * props.intervalMs,
    run: () => (active.value = i + 1),
  })),
  loopMs: props.phrases.length * props.intervalMs,
  inView: computed(() => inView.value && props.phrases.length > 1),
  reduced,
  onReset: () => (active.value = 0),
});

function place(i: number): string {
  if (i === active.value) return "translate-y-0 opacity-100";
  const prev = (active.value + props.phrases.length - 1) % props.phrases.length;
  return i === prev ? "-translate-y-[0.3em] opacity-0" : "translate-y-[0.3em] opacity-0";
}
</script>

<template>
  <span ref="root" class="phrase-rotator isolate">
    <span class="sr-only">{{ phrases[0] }}</span>
    <span aria-hidden="true" class="inline-grid max-w-full">
      <span
        v-for="(phrase, i) in phrases"
        :key="phrase"
        data-phrase
        class="col-start-1 row-start-1 justify-self-start text-primary transition-[opacity,translate] duration-450 ease-[cubic-bezier(0.22,1,0.36,1)]"
        :class="place(i)"
      >
        <span class="rotator-mark" :class="highlight && i === active && 'is-on'">{{ phrase }}</span>
      </span>
    </span>
  </span>
</template>
