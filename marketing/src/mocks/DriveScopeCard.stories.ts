import type { Meta, StoryObj } from "@storybook/vue3-vite";
import DriveScopeCard from "./DriveScopeCard.vue";
import { driveCopy } from "./mockProps";

const meta: Meta<typeof DriveScopeCard> = {
  title: "Mocks/DriveScopeCard",
  component: DriveScopeCard,
  args: { copy: driveCopy },
  render: (args) => ({
    components: { DriveScopeCard },
    setup: () => ({ args }),
    template: `<div class="max-w-lg bg-base-200 p-4"><DriveScopeCard v-bind="args" /></div>`,
  }),
};
export default meta;
type Story = StoryObj<typeof DriveScopeCard>;

export const Default: Story = {};
