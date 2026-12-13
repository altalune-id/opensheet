import type { Meta, StoryObj } from "@storybook/vue3-vite";
import FaqList from "./FaqList.vue";

const meta: Meta<typeof FaqList> = {
  title: "Components/FaqList",
  component: FaqList,
  args: {
    items: [
      { q: "Is it free?", a: "Yes, at launch. We will tell you before anything changes." },
      { q: "Do I need to code?", a: "Not to publish a tab." },
      { q: "Does my sheet need a special layout?", a: "Headers in row 1 and an id column." },
    ],
  },
  render: (args) => ({
    components: { FaqList },
    setup: () => ({ args }),
    template: `<div class="px-4 py-16"><FaqList v-bind="args" /></div>`,
  }),
};
export default meta;
type Story = StoryObj<typeof FaqList>;

export const AllClosed: Story = {};
export const OneOpen: Story = {
  play: async ({ canvasElement }) => {
    canvasElement.querySelector("details")?.setAttribute("open", "");
  },
};
