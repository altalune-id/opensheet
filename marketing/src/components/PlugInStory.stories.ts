import type { Meta, StoryObj } from "@storybook/vue3-vite";
import PlugInStory from "./PlugInStory.vue";

const meta: Meta<typeof PlugInStory> = {
  title: "Components/PlugInStory",
  component: PlugInStory,
  args: {
    steps: [
      { title: "Connect Google.", body: "Pick the spreadsheet you want to share." },
      { title: "Publish a tab.", body: "Give it a short name for its URL." },
      { title: "Fetch your rows.", body: "Call the URL with your key." },
    ],
  },
  render: (args) => ({
    components: { PlugInStory },
    setup: () => ({ args }),
    template: `<div class="mx-auto max-w-6xl p-6"><PlugInStory v-bind="args" /></div>`,
  }),
};
export default meta;
type Story = StoryObj<typeof PlugInStory>;

export const Default: Story = {};
export const ReducedMotion: Story = { globals: { motion: "reduce" } };
