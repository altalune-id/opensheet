import type { Meta, StoryObj } from "@storybook/vue3-vite";
import PublishCard from "./PublishCard.vue";
import { publishCopy } from "./mockProps";

const meta: Meta<typeof PublishCard> = {
  title: "Mocks/PublishCard",
  component: PublishCard,
  args: { copy: publishCopy },
  render: (args) => ({
    components: { PublishCard },
    setup: () => ({ args }),
    template: `<div class="max-w-lg bg-base-200 p-4"><PublishCard v-bind="args" /></div>`,
  }),
};
export default meta;
type Story = StoryObj<typeof PublishCard>;

export const Default: Story = {};
