import { expect } from "storybook/test";

import preview from "#.storybook/preview";
import { FranziDedication } from "@/features/appearance/components/franzi-dedication.tsx";
import { m } from "@/paraglide/messages.js";

const meta = preview.meta({
  component: FranziDedication,
});

// The Franzi scheme shows the dedication.
export const Default = meta.story({
  globals: { colorScheme: "franzi" },
  play: async ({ canvas }) => {
    await expect(await canvas.findByText(m.franziDedication())).toBeVisible();
  },
});

// Any other scheme has none.
export const OtherScheme = meta.story({
  globals: { colorScheme: "light" },
  play: async ({ canvas }) => {
    await expect(canvas.queryByText(m.franziDedication())).not.toBeInTheDocument();
  },
});

// The dedication in German.
export const German = meta.story({
  globals: { colorScheme: "franzi", locale: "de" },
  play: async ({ canvas }) => {
    await expect(await canvas.findByText(m.franziDedication({}, { locale: "de" }))).toBeVisible();
  },
});
