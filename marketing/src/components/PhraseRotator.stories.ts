import type { Meta, StoryObj } from "@storybook/vue3-vite";
import PhraseRotator from "./PhraseRotator.vue";

const meta: Meta<typeof PhraseRotator> = {
  title: "Components/PhraseRotator",
  component: PhraseRotator,
  args: {
    phrases: ["track every coin", "close every month", "ask in plain words", "keep it private"],
  },
  render: (args) => ({
    components: { PhraseRotator },
    setup: () => ({ args }),
    template: `<h1 class="font-display text-display-1 font-extrabold p-6">Money, <PhraseRotator v-bind="args" /></h1>`,
  }),
};
export default meta;
type Story = StoryObj<typeof PhraseRotator>;

export const Cycling: Story = {};
export const SinglePhrase: Story = { args: { phrases: ["one steady phrase"] } };
export const LongPhrase: Story = {
  args: { phrases: ["a much longer phrase that tests the widest cell", "short"] },
};
export const ReducedMotion: Story = { globals: { motion: "reduce" } };
