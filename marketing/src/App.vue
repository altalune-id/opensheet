<script setup lang="ts">
import { useHead } from "@unhead/vue";
import geist from "@fontsource-variable/geist/files/geist-latin-wght-normal.woff2?url";
import geistMono from "@fontsource-variable/geist-mono/files/geist-mono-latin-wght-normal.woff2?url";
import "./styles/main.css";

useHead({
  link: [geist, geistMono].map((href) => ({
    rel: "preload",
    as: "font",
    type: "font/woff2",
    href,
    crossorigin: "",
  })),
});
</script>

<template>
  <RouterView />
</template>
