import { expect } from "storybook/test";

import preview from "#.storybook/preview";
import { Glitter } from "@/features/appearance/components/glitter.tsx";

const meta = preview.meta({
  component: Glitter,
  parameters: { layout: "fullscreen" },
});

// The Franzi scheme covers the canvas with glitter, which a screen reader doesn't read.
export const Default = meta.story({
  globals: { colorScheme: "franzi" },
  play: async ({ canvas }) => {
    await expect(await canvas.findByTestId("glitter")).toHaveAttribute("aria-hidden", "true");
  },
});

// Any other scheme has none.
export const OtherScheme = meta.story({
  globals: { colorScheme: "light" },
  play: async ({ canvas }) => {
    await expect(canvas.queryByTestId("glitter")).not.toBeInTheDocument();
  },
});
