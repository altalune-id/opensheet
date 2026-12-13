import type { Meta, StoryObj } from "@storybook/vue3-vite";
import KeyChip from "./KeyChip.vue";

const meta: Meta<typeof KeyChip> = {
  title: "Mocks/KeyChip",
  component: KeyChip,
  args: { prefix: "osk_", scopes: ["sheets:read"] },
  render: (args) => ({
    components: { KeyChip },
    setup: () => ({ args }),
    template: `<div class="bg-neutral p-4 font-mono text-xs"><KeyChip v-bind="args" /></div>`,
  }),
};
export default meta;
type Story = StoryObj<typeof KeyChip>;

export const Default: Story = {};
