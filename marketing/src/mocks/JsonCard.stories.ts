import type { Meta, StoryObj } from "@storybook/vue3-vite";
import { rowObject } from "./demo";
import JsonCard from "./JsonCard.vue";

const meta: Meta<typeof JsonCard> = {
  title: "Mocks/JsonCard",
  component: JsonCard,
  args: {
    request: "GET …/sheets/products/rows/p-03",
    body: rowObject(2),
    status: "200",
    prefix: "osk_",
    scopes: ["sheets:read"],
  },
  render: (args) => ({
    components: { JsonCard },
    setup: () => ({ args }),
    template: `<div class="max-w-md bg-base-200 p-4"><JsonCard v-bind="args" /></div>`,
  }),
};
export default meta;
type Story = StoryObj<typeof JsonCard>;

export const Shown: Story = {};
export const Swapping: Story = { args: { highlight: true, statusShown: false } };
export const Waiting: Story = { args: { scopeShown: false, statusShown: false } };
