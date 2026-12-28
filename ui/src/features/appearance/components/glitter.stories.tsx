import { expect } from "storybook/test";

import preview from "#.storybook/preview";
import { Glitter } from "@/features/appearance/components/glitter.tsx";

const meta = preview.meta({
  component: Glitter,
  parameters: { layout: "fullscreen" },
});

// The Franzi scheme covers the canvas with glitter, which a screen reader doesn't read. Its sparkles
// twinkle in a few groups: an animation for each one would keep the browser busy.
export const Default = meta.story({
  globals: { colorScheme: "franzi" },
  play: async ({ canvas }) => {
    const glitter = await canvas.findByTestId("glitter");
    await expect(glitter).toHaveAttribute("aria-hidden", "true");
    await expect(glitter.getAnimations({ subtree: true })).toHaveLength(6);
  },
});

// Any other scheme has none.
export const OtherScheme = meta.story({
  globals: { colorScheme: "light" },
  play: async ({ canvas }) => {
    await expect(canvas.queryByTestId("glitter")).not.toBeInTheDocument();
  },
});
