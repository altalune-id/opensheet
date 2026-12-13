import type { Meta, StoryObj } from "@storybook/vue3-vite";
import PickerMini from "./PickerMini.vue";
import { pickerCopy } from "./mockProps";

const meta: Meta<typeof PickerMini> = {
  title: "Mocks/PickerMini",
  component: PickerMini,
  args: { copy: pickerCopy },
  render: (args) => ({
    components: { PickerMini },
    setup: () => ({ args }),
    template: `<div class="max-w-lg bg-base-200 p-4"><PickerMini v-bind="args" /></div>`,
  }),
};
export default meta;
type Story = StoryObj<typeof PickerMini>;

export const Default: Story = {};
