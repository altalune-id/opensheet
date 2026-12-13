import { mount } from "@vue/test-utils";
import { computed, nextTick } from "vue";
import { describe, expect, it } from "vite-plus/test";
import PausableStage from "./PausableStage.vue";
import { pauseLabelsKey } from "./pauseLabels";

const labels = computed(() => ({ pauseLabel: "Pause animation", playLabel: "Play animation" }));

async function stage(slots: Record<string, string>) {
  const w = mount(PausableStage, {
    slots,
    global: { provide: { [pauseLabelsKey as symbol]: labels } },
  });
  await nextTick();
  return w;
}

describe("PausableStage", () => {
  it("puts the pause button in a bar above the picture, never on it", async () => {
    const w = await stage({ default: '<div role="img" aria-label="pic"><i>picture</i></div>' });
    const button = w.find('button[aria-label="Pause animation"]');
    expect(button.exists()).toBe(true);
    expect(button.element.closest('[role="img"]')).toBeNull();
    expect(button.classes()).not.toContain("absolute");
    const bar = button.element.parentElement!;
    expect(bar.compareDocumentPosition(w.find('[role="img"]').element)).toBe(
      Node.DOCUMENT_POSITION_FOLLOWING,
    );
  });

  it("shows the caption left of the button", async () => {
    const w = await stage({ default: "<i>picture</i>", caption: "<span>products tab</span>" });
    const bar = w.find("button").element.parentElement!;
    expect(bar.firstElementChild!.textContent).toBe("products tab");
    expect(bar.lastElementChild!.tagName).toBe("BUTTON");
  });

  it("has no corner mode", () => {
    expect("corner" in ((PausableStage as { props?: object }).props ?? {})).toBe(false);
  });
});
