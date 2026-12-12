import { http, HttpResponse } from "msw";
// Only the package root exports RouterProvider.
import { RouterProvider } from "react-aria-components";
import { expect, fn, waitFor, within } from "storybook/test";

import preview from "#.storybook/preview";
import { getListSigningKeysMockHandler } from "@/api/gen/client/signing-keys/signing-keys.msw.ts";
import { DistributionIndex } from "@/features/repositories/components/distribution-index.tsx";
import { m } from "@/paraglide/messages.js";

import type { IndexResponse } from "@/api/gen/client/model/indexResponse.ts";
import type { SigningKeyResponse } from "@/api/gen/client/model/signingKeyResponse.ts";

const repositoryId = "00000000-0000-4000-8000-000000000401";

const releases: SigningKeyResponse = {
  id: "00000000-0000-4000-8000-000000000601",
  name: "releases",
  fingerprint: "0123456789ABCDEF0123456789ABCDEF01234567",
};

// An index of a deb distribution, signed by releases.
const signed: IndexResponse = {
  version: 3,
  builtAt: new Date(Date.now() - 2 * 60 * 60 * 1000).toISOString(),
  signingKeyId: releases.id,
  fingerprint: releases.fingerprint,
  files: [
    { path: "InRelease", size: 2841, sha256: "3f".repeat(32) },
    { path: "Release", size: 1987, sha256: "a7".repeat(32) },
    { path: "Release.gpg", size: 833, sha256: "0c".repeat(32) },
    { path: "main/binary-amd64/Packages.gz", size: 1290, sha256: "d4".repeat(32) },
    { path: "main/binary-amd64/Packages.xz", size: 1332, sha256: "e9".repeat(32) },
  ],
};

// The router that React Aria's links navigate through, as root-layout.tsx provides it.
const navigate = fn();

// Answers the index endpoint with index, or with a problem of this status.
function indexHandler(index: IndexResponse | number) {
  return http.get("/api/v1/repositories/:id/distributions/:name/index", () =>
    typeof index === "number"
      ? HttpResponse.json(
          {
            type: "https://pkgsilo/problems/distribution-not-found",
            title: "Problem",
            status: index,
          },
          { status: index, headers: { "Content-Type": "application/problem+json" } },
        )
      : HttpResponse.json({ data: index }),
  );
}

// The value of the summary's item with this label.
function valueOf(canvas: HTMLElement, label: string) {
  const term = within(canvas)
    .getAllByRole("term")
    .find((element) => element.textContent === label);
  const value = term?.nextElementSibling;
  if (!(value instanceof HTMLElement)) {
    throw new Error(`no value for ${label}`);
  }
  return value;
}

const meta = preview.meta({
  component: DistributionIndex,
  args: { repositoryId, distribution: "stable" },
  beforeEach: ({ msw }) => {
    msw.use(
      indexHandler(signed),
      getListSigningKeysMockHandler({
        data: [releases],
        pagination: { offset: 0, limit: 100, nextOffset: null },
      }),
    );
  },
  decorators: [
    (Story) => (
      <RouterProvider navigate={navigate}>
        <Story />
      </RouterProvider>
    ),
  ],
});

// A signed index: its version, when it was built, the key with its whole fingerprint, and its files.
export const Signed = meta.story({
  play: async ({ canvas, canvasElement }) => {
    await expect(await canvas.findByRole("link", { name: "releases" })).toBeVisible();
    await expect(valueOf(canvasElement, m.distributionIndexVersion())).toHaveTextContent("3");
    await expect(
      canvas.getByText("0123 4567 89AB CDEF 0123 4567 89AB CDEF 0123 4567"),
    ).toBeVisible();
    const grid = canvas.getByRole("grid", { name: m.distributionIndexFiles() });
    await waitFor(async () => {
      await expect(within(grid).getAllByRole("row")).toHaveLength(5);
    });
    await expect(within(grid).getByText("InRelease")).toBeInTheDocument();
  },
});

// An unsigned index says Unsigned instead of a key.
export const Unsigned = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(
      indexHandler({
        ...signed,
        signingKeyId: null,
        fingerprint: null,
        files: signed.files?.filter(({ path }) => path !== "InRelease" && path !== "Release.gpg"),
      }),
    );
  },
  play: async ({ canvas, canvasElement }) => {
    await canvas.findByText(m.repositoryUnsigned());
    await expect(valueOf(canvasElement, m.distributionIndexSigningKey())).toHaveTextContent(
      m.repositoryUnsigned(),
    );
  },
});

// A distribution without an index yet says so.
export const Missing = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(indexHandler(404));
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByText(m.distributionIndexMissing())).toBeVisible();
  },
});

// An index that fails to load says so.
export const Failed = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(indexHandler(500));
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByRole("alert")).toHaveTextContent(m.distributionIndexFailed());
  },
});
