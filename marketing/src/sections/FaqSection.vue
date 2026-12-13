<script setup lang="ts">
import type { SiteCopy } from "../content";
import FaqList from "../components/FaqList.vue";
import { site } from "../site";
import Eyebrow from "./Eyebrow.vue";

defineProps<{ copy: SiteCopy["faq"] }>();

const repoLabel = site.githubUrl.replace(/^https:\/\//, "");
</script>

<template>
  <section
    id="faq"
    class="mx-auto flex max-w-[880px] flex-col gap-7 px-4 py-[clamp(4rem,8vw,7rem)] md:px-8"
  >
    <div class="flex flex-col gap-3.5">
      <Eyebrow>{{ copy.eyebrow }}</Eyebrow>
      <h2 class="font-display text-display-2 font-semibold">{{ copy.title }}</h2>
    </div>
    <FaqList :items="copy.items">
      <template #item-7>
        <p class="pb-5">
          {{ copy.items[6]!.a }}
          <a class="link link-primary [overflow-wrap:anywhere]" :href="site.githubUrl">{{
            repoLabel
          }}</a>
        </p>
      </template>
    </FaqList>
  </section>
</template>
