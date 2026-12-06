import { expect } from "storybook/test";

import preview from "#.storybook/preview";
import { getListIdentitiesMockHandler } from "@/api/gen/client/identities/identities.msw.ts";
import { DistributionProperties } from "@/features/repositories/components/distribution-properties.tsx";
import { m } from "@/paraglide/messages.js";

const ada = {
  id: "00000000-0000-4000-8000-000000000002",
  username: "ada",
  displayName: "Ada Lovelace",
};

const meta = preview.meta({
  component: DistributionProperties,
  args: {
    distribution: {
      name: "stable",
      createdBy: ada.id,
      createdAt: new Date(Date.now() - 3 * 24 * 60 * 60 * 1000).toISOString(),
    },
  },
  beforeEach: ({ msw }) => {
    msw.use(
      getListIdentitiesMockHandler({
        data: [ada],
        pagination: { offset: 0, limit: 100, nextOffset: null },
      }),
    );
  },
  decorators: [
    (Story) => (
      <div style={{ inlineSize: "20rem" }}>
        <Story />
      </div>
    ),
  ],
});

// Who created the distribution, and when.
export const Everything = meta.story({
  play: async ({ canvas }) => {
    await expect(canvas.getAllByRole("term").map((term) => term.textContent)).toEqual([
      m.repositoryDistributionCreatedBy(),
      m.repositoryDistributionCreatedAt(),
    ]);
    await expect(await canvas.findByText(ada.displayName)).toBeVisible();
    await expect(canvas.getByText("3 days ago")).toBeVisible();
  },
});

// Without the fields that the actor can't read, their rows are absent.
export const Hidden = meta.story({
  args: { distribution: { name: "stable" } },
  play: async ({ canvas }) => {
    await expect(canvas.queryAllByRole("term")).toHaveLength(0);
  },
});

// The labels in German.
export const German = meta.story({
  globals: { locale: "de" },
  play: async ({ canvas }) => {
    await expect(canvas.getAllByRole("term").map((term) => term.textContent)).toEqual([
      m.repositoryDistributionCreatedBy({}, { locale: "de" }),
      m.repositoryDistributionCreatedAt({}, { locale: "de" }),
    ]);
  },
});
