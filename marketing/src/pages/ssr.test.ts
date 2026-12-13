import { headSymbol } from "@unhead/vue";
import { createHead } from "@unhead/vue/client";
import { createSSRApp, defineComponent, h, provide } from "vue";
import { renderToString } from "vue/server-renderer";
import { describe, expect, it } from "vite-plus/test";
import { copy } from "../content";
import { hydrationWarnings } from "../shared/testing/hydrate";
import HomePage from "./HomePage.vue";

const Page = defineComponent({
  props: { locale: { type: String as () => "en" | "id", required: true } },
  setup(props) {
    provide(headSymbol, createHead());
    return () => h(HomePage, { locale: props.locale });
  },
});

describe.each(["en", "id"] as const)("HomePage %s on the server", (locale) => {
  it("renders the final frames with no hidden reveal", async () => {
    const html = await renderToString(createSSRApp({ render: () => h(Page, { locale }) }));
    expect(html).toContain(copy[locale].hero.headline);
    expect(html).not.toContain('data-inview="false"');
    expect(html).not.toContain("is-live");
    expect(html).toContain("is-inserted");
    expect(html).toContain("&quot;p-03&quot;");
  });

  it("hydrates without a mismatch", async () => {
    expect(await hydrationWarnings(Page, { locale })).toEqual([]);
  });
});
