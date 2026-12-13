import type { Meta, StoryObj } from "@storybook/vue3-vite";
import CachePurgeMock from "./CachePurgeMock.vue";
import { cacheCopy } from "./mockProps";

const meta: Meta<typeof CachePurgeMock> = {
  title: "Mocks/CachePurgeMock",
  component: CachePurgeMock,
  args: { copy: cacheCopy },
  render: (args) => ({
    components: { CachePurgeMock },
    setup: () => ({ args }),
    template: `<div class="max-w-lg bg-base-200 p-4"><CachePurgeMock v-bind="args" /></div>`,
  }),
};
export default meta;
type Story = StoryObj<typeof CachePurgeMock>;

export const Looping: Story = {};
export const ReducedMotion: Story = { globals: { motion: "reduce" } };
