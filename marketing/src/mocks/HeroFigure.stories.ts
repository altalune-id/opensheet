import type { Meta, StoryObj } from "@storybook/vue3-vite";
import { id } from "../content/id";
import HeroFigure from "./HeroFigure.vue";
import { heroCopy, mockProps } from "./mockProps";

const meta: Meta<typeof HeroFigure> = {
  title: "Mocks/HeroFigure",
  component: HeroFigure,
  args: { copy: heroCopy },
  render: (args) => ({
    components: { HeroFigure },
    setup: () => ({ args }),
    template: `<div class="mx-auto max-w-6xl p-6"><HeroFigure v-bind="args" /></div>`,
  }),
};
export default meta;
type Story = StoryObj<typeof HeroFigure>;

export const Default: Story = {};
export const Indonesian: Story = { args: { copy: mockProps(id.mocks).hero } };
export const ReducedMotion: Story = { globals: { motion: "reduce" } };
