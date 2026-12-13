<script setup lang="ts">
import { computed } from "vue";
import type { SiteCopy } from "../content";
import GitHubMark from "../shared/components/GitHubMark.vue";
import { site } from "../site";
import Eyebrow from "./Eyebrow.vue";

const props = defineProps<{ copy: SiteCopy["openSource"] }>();

const skillParts = computed(() => props.copy.self.skillLine.split(props.copy.self.skillLink));
const card =
  "flex flex-col gap-3.5 rounded-box border border-base-300 bg-base-100 p-[clamp(20px,3vw,28px)] shadow-card";
const more = "link link-primary text-sm font-semibold no-underline hover:underline";
</script>

<template>
  <section id="open-source" class="border-b border-base-300">
    <div
      class="mx-auto flex max-w-6xl flex-col gap-[clamp(32px,4vw,48px)] px-4 py-[clamp(4rem,8vw,7rem)] md:px-8"
    >
      <div class="flex flex-wrap items-end justify-between gap-x-10 gap-y-4">
        <div class="flex max-w-[640px] flex-col gap-3.5">
          <Eyebrow>{{ copy.eyebrow }}</Eyebrow>
          <h2 class="font-display text-display-2 font-semibold text-balance">{{ copy.title }}</h2>
          <p class="text-lg leading-[1.6] text-pretty text-muted">{{ copy.body }}</p>
        </div>
        <div class="flex flex-wrap items-center gap-2.5">
          <span
            class="inline-flex h-8 items-center rounded-[4px] border border-base-300 px-2.5 font-mono text-[13px]"
            >{{ copy.license }}</span
          >
          <a class="btn btn-outline h-10 gap-2 px-3.5 text-sm" :href="site.githubUrl"
            ><GitHubMark class="size-4" />{{ copy.githubLabel }}</a
          >
        </div>
      </div>
      <div class="grid grid-cols-[repeat(auto-fit,minmax(min(100%,340px),1fr))] gap-4">
        <div :class="card">
          <h3 class="text-[22px] font-semibold tracking-[-0.02em]">{{ copy.cloud.title }}</h3>
          <p class="text-[15px] leading-[1.55] text-pretty text-muted">{{ copy.cloud.body }}</p>
          <span
            class="flex h-[38px] items-center overflow-hidden rounded-field border border-base-300 bg-base-200 px-3 font-mono text-[13px]"
            ><span class="truncate">{{ site.hostedHost }}</span></span
          >
          <ul class="flex flex-col gap-2 text-[15px]">
            <li v-for="point in copy.cloud.points" :key="point" class="flex items-start gap-2.5">
              <svg
                viewBox="0 0 24 24"
                class="mt-[3px] size-[18px] shrink-0 text-primary"
                fill="none"
                stroke="currentColor"
                stroke-width="2.6"
                stroke-linecap="round"
                stroke-linejoin="round"
                aria-hidden="true"
              >
                <path d="M5 12l4 4 10-10" /></svg
              >{{ point }}
            </li>
          </ul>
          <a
            class="btn btn-primary mt-auto h-11 self-start px-[18px] text-[15px]"
            :href="site.loginUrl"
            >{{ copy.cloud.cta }}</a
          >
        </div>
        <div :class="card">
          <h3 class="text-[22px] font-semibold tracking-[-0.02em]">{{ copy.self.title }}</h3>
          <p class="text-[15px] leading-[1.55] text-pretty text-muted">{{ copy.self.body }}</p>
          <div class="overflow-hidden rounded-box border border-base-300">
            <a
              class="flex flex-col gap-0.5 px-3.5 py-3 text-base-content hover:bg-base-200"
              :href="site.packageUrl"
              ><span class="font-semibold">{{ copy.self.docker }}</span
              ><span class="font-mono text-[13px] [overflow-wrap:anywhere] text-muted">{{
                site.image
              }}</span></a
            >
            <a
              class="flex flex-col gap-0.5 border-t border-base-300 px-3.5 py-3 text-base-content hover:bg-base-200"
              :href="site.releasesUrl"
              ><span class="font-semibold">{{ copy.self.binary }}</span
              ><span class="text-[13px] font-semibold text-primary"
                >{{ copy.self.binaryLink }} <span aria-hidden="true">→</span></span
              ></a
            >
          </div>
          <p class="text-sm text-muted">{{ copy.self.db }}</p>
          <div class="mt-auto flex flex-wrap items-center gap-x-4 gap-y-2">
            <a
              class="btn h-[42px] gap-2 border-base-300 bg-base-100 px-3.5 text-sm hover:border-base-content"
              :href="site.githubUrl"
              ><GitHubMark class="size-4" />GitHub</a
            >
            <a :class="more" :href="site.deployGuideUrl"
              >{{ copy.self.deployLabel }} <span aria-hidden="true">→</span></a
            >
            <a :class="more" :href="site.googleSetupUrl"
              >{{ copy.self.googleLinkLabel }} <span aria-hidden="true">→</span></a
            >
            <a :class="more" :href="site.docsUrl"
              >{{ copy.self.docsLabel }} <span aria-hidden="true">→</span></a
            >
          </div>
        </div>
      </div>
      <p class="text-[15px] text-muted">
        {{ skillParts[0]
        }}<a class="link link-primary font-mono text-sm" :href="site.skillUrl">{{
          copy.self.skillLink
        }}</a
        >{{ skillParts[1] }}
      </p>
    </div>
  </section>
</template>
