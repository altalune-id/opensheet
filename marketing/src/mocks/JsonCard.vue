<script setup lang="ts">
import { computed } from "vue";
import { highlight as tokenize, type TokenKind } from "../components/highlight";
import KeyChip from "./KeyChip.vue";
import UrlLine from "./UrlLine.vue";

const props = withDefaults(
  defineProps<{
    request: string;
    body: Record<string, string>;
    status: string;
    prefix: string;
    scopes: string[];
    statusShown?: boolean;
    scopeShown?: boolean;
    highlight?: boolean;
  }>(),
  { statusShown: true, scopeShown: true, highlight: false },
);

const tokenClass: Record<TokenKind, string> = {
  key: "text-code-key",
  str: "text-code-str",
  url: "text-code-num",
  muted: "text-code-muted",
  plain: "",
};

const method = computed(() => props.request.split(" ")[0]);
const path = computed(() => props.request.slice(method.value!.length + 1));
const lines = computed(() => tokenize(JSON.stringify(props.body, null, 2), "json"));
</script>

<template>
  <div
    class="overflow-hidden rounded-box border border-panel-line bg-neutral font-mono text-[13px] leading-[22px] text-neutral-content shadow-[0_30px_60px_-30px_oklch(15%_0.02_160/0.7)]"
  >
    <div data-head class="flex h-11 items-center gap-2.5 border-b border-panel-rule px-3.5">
      <span data-method class="text-code-key">{{ method }}</span>
      <span data-request class="min-w-0 flex-1 text-code-num"><UrlLine :url="path" /></span>
      <span
        data-status
        class="pop inline-flex h-[22px] shrink-0 items-center rounded-[4px] bg-panel-ok px-2 text-xs font-semibold text-panel-ok-content"
        :class="statusShown && 'is-shown'"
        >{{ status }}</span
      >
    </div>
    <div
      data-auth
      class="flex flex-wrap items-center gap-x-2 gap-y-1.5 px-3.5 pt-2 text-xs whitespace-nowrap text-code-muted"
    >
      <span>Authorization: Bearer</span>
      <KeyChip :prefix="prefix" :scopes="scopes" :scope-shown="scopeShown" />
    </div>
    <pre class="m-0 px-3.5 pt-2 pb-3.5 font-mono whitespace-pre"><span data-json><span
      v-for="(tokens, i) in lines"
      :key="i"
      class="json-line -mx-1.5 block px-1.5"
      :class="highlight && i > 0 && i < lines.length - 1 && 'is-hl'"
    ><span v-for="(token, j) in tokens" :key="j" :class="tokenClass[token.kind]">{{ token.text }}</span>{{ i < lines.length - 1 ? "\n" : "" }}</span></span></pre>
  </div>
</template>
