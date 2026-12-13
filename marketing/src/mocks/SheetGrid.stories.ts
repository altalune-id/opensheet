import type { Meta, StoryObj } from "@storybook/vue3-vite";
import { columns, rows } from "./demo";
import SheetGrid from "./SheetGrid.vue";

const meta: Meta<typeof SheetGrid> = {
  title: "Mocks/SheetGrid",
  component: SheetGrid,
  args: { columns: [...columns], rows },
  render: (args) => ({
    components: { SheetGrid },
    setup: () => ({ args }),
    template: `<div class="max-w-md bg-base-200 p-4"><SheetGrid v-bind="args" /></div>`,
  }),
};
export default meta;
type Story = StoryObj<typeof SheetGrid>;

export const Default: Story = {};
export const Selected: Story = { args: { selected: 2 } };
export const Matched: Story = { args: { matched: [2, 4] } };
export const Query: Story = { args: { size: "md", matched: [1, 2, 3] } };
export const Small: Story = {
  args: { size: "sm", newRow: ["p-06", "Bucket hat", "110000", "8"], inserted: true },
};
