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

const grace = {
  id: "00000000-0000-4000-8000-000000000003",
  username: "grace",
  displayName: "Grace Hopper",
};

const meta = preview.meta({
  component: DistributionProperties,
  args: {
    distribution: {
      name: "stable",
      maxVersions: 1200,
      createdBy: ada.id,
      createdAt: new Date(Date.now() - 3 * 24 * 60 * 60 * 1000).toISOString(),
      updatedBy: grace.id,
      updatedAt: new Date(Date.now() - 2 * 24 * 60 * 60 * 1000).toISOString(),
    },
  },
  beforeEach: ({ msw }) => {
    msw.use(
      getListIdentitiesMockHandler({
        data: [ada, grace],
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

// How many versions the distribution keeps, who created and last changed it, and when.
export const Everything = meta.story({
  play: async ({ canvas }) => {
    await expect(canvas.getAllByRole("term").map((term) => term.textContent)).toEqual([
      m.repositoryDistributionMaxVersions(),
      m.repositoryDistributionCreatedBy(),
      m.repositoryDistributionCreatedAt(),
      m.repositoryDistributionUpdatedBy(),
      m.repositoryDistributionUpdatedAt(),
    ]);
    await expect(await canvas.findByText(ada.displayName)).toBeVisible();
    await expect(canvas.getByText("3 days ago")).toBeVisible();
    await expect(await canvas.findByText(grace.displayName)).toBeVisible();
    await expect(canvas.getByText("2 days ago")).toBeVisible();
    await expect(canvas.getByText("1,200")).toBeVisible();
  },
});

// Without a limit, the distribution keeps all versions.
export const Unlimited = meta.story({
  args: { distribution: { name: "stable", maxVersions: 0 } },
  play: async ({ canvas }) => {
    await expect(canvas.getByText(m.repositoryDistributionMaxVersionsAll())).toBeVisible();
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
      m.repositoryDistributionMaxVersions({}, { locale: "de" }),
      m.repositoryDistributionCreatedBy({}, { locale: "de" }),
      m.repositoryDistributionCreatedAt({}, { locale: "de" }),
      m.repositoryDistributionUpdatedBy({}, { locale: "de" }),
      m.repositoryDistributionUpdatedAt({}, { locale: "de" }),
    ]);
  },
});
