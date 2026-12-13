import type { Meta, StoryObj } from "@storybook/vue3-vite";
import KeyForm from "./KeyForm.vue";
import { keyProps } from "./mockProps";

const meta: Meta<typeof KeyForm> = {
  title: "Mocks/KeyForm",
  component: KeyForm,
  args: keyProps,
  render: (args) => ({
    components: { KeyForm },
    setup: () => ({ args }),
    template: `<div class="max-w-lg bg-base-200 p-4"><KeyForm v-bind="args" /></div>`,
  }),
};
export default meta;
type Story = StoryObj<typeof KeyForm>;

export const Default: Story = {};
