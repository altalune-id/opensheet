import type { Meta, StoryObj } from "@storybook/vue3-vite";
import { playgroundProps } from "../mocks/mockProps";
import QueryPlayground from "./QueryPlayground.vue";

const meta: Meta<typeof QueryPlayground> = {
  title: "Components/QueryPlayground",
  component: QueryPlayground,
  args: playgroundProps,
  render: (args) => ({
    components: { QueryPlayground },
    setup: () => ({ args }),
    template: `<div class="max-w-6xl bg-base-200 p-4"><QueryPlayground v-bind="args" /></div>`,
  }),
};
export default meta;
type Story = StoryObj<typeof QueryPlayground>;

export const AutoCycle: Story = {};
export const Pinned: Story = {
  play: ({ canvasElement }) => {
    canvasElement.querySelectorAll("button")[2]?.click();
  },
};
export const Mobile390: Story = { globals: { viewport: { value: "mobile" } } };
export const ReducedMotion: Story = { globals: { motion: "reduce" } };
export const NoJs: Story = {
  globals: { motion: "reduce" },
  parameters: {
    docs: { description: { story: "Same markup as the server render: preset 1, full text." } },
  },
};
