import type { Meta, StoryObj } from "@storybook/vue3-vite";
import FetchMini from "./FetchMini.vue";
import { fetchCopy } from "./mockProps";

const meta: Meta<typeof FetchMini> = {
  title: "Mocks/FetchMini",
  component: FetchMini,
  args: { copy: fetchCopy, active: true },
  render: (args) => ({
    components: { FetchMini },
    setup: () => ({ args }),
    template: `<div class="max-w-sm bg-base-200 p-4"><FetchMini v-bind="args" /></div>`,
  }),
};
export default meta;
type Story = StoryObj<typeof FetchMini>;

export const Active: Story = {};
export const Waiting: Story = { args: { active: false } };
