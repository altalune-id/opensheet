import type { Meta, StoryObj } from "@storybook/vue3-vite";
import WriteRowMock from "./WriteRowMock.vue";
import { writeProps } from "./mockProps";

const meta: Meta<typeof WriteRowMock> = {
  title: "Mocks/WriteRowMock",
  component: WriteRowMock,
  args: writeProps,
  render: (args) => ({
    components: { WriteRowMock },
    setup: () => ({ args }),
    template: `<div class="max-w-lg bg-base-200 p-4"><WriteRowMock v-bind="args" /></div>`,
  }),
};
export default meta;
type Story = StoryObj<typeof WriteRowMock>;

export const Looping: Story = {};
export const ReducedMotion: Story = { globals: { motion: "reduce" } };
