import { http, HttpResponse } from "msw";
import { expect, spyOn, waitFor } from "storybook/test";

import preview from "#.storybook/preview";
import { DistributionUse } from "@/features/repositories/components/distribution-use.tsx";
import { m } from "@/paraglide/messages.js";

import type { IndexResponse } from "@/api/gen/client/model/indexResponse.ts";

const repositoryId = "00000000-0000-4000-8000-000000000401";
const releasesId = "00000000-0000-4000-8000-000000000601";
const origin = "https://pkgs.example.com";

// The distribution's current index, which tells whether it's signed.
function index(signingKeyId: string | null): IndexResponse {
  return {
    version: 1,
    builtAt: new Date().toISOString(),
    signingKeyId,
    fingerprint: signingKeyId === null ? null : "0123456789ABCDEF0123456789ABCDEF01234567",
    files: [],
  };
}

function indexHandler(signingKeyId: string | null) {
  return http.get("/api/v1/repositories/:id/distributions/:name/index", () =>
    HttpResponse.json({ data: index(signingKeyId) }),
  );
}

const meta = preview.meta({
  component: DistributionUse,
  args: {
    repositoryId,
    repositoryName: "internal",
    format: "deb" as const,
    distribution: "bookworm",
    signingKeyId: releasesId,
    origin,
  },
  beforeEach: ({ msw }) => {
    msw.use(indexHandler(releasesId));
  },
});

// apt for a signed deb repository: the key, the source with Signed-By, and the credentials, each
// copied with its button.
export const Apt = meta.story({
  play: async ({ canvas, userEvent }) => {
    await expect(
      canvas.getByRole("heading", { level: 3, name: m.distributionUseApt() }),
    ).toBeVisible();
    await expect(canvas.getByText(/Signed-By: \/etc\/apt\/keyrings\/internal\.asc/)).toBeVisible();
    await expect(
      canvas.getByText(new RegExp(`machine ${origin.replaceAll(".", "\\.")}/repos/internal/`)),
    ).toBeVisible();

    const writeText = spyOn(navigator.clipboard, "writeText").mockResolvedValue();
    await userEvent.click(canvas.getByRole("button", { name: m.distributionUseCopyCommand() }));
    await waitFor(async () => {
      await expect(writeText).toHaveBeenCalledWith(
        expect.stringContaining(
          `-o /etc/apt/keyrings/internal.asc ${origin}/repos/internal/key.asc`,
        ),
      );
    });
  },
});

// An unsigned deb repository: apt trusts it, which a warning explains, and there's no key to
// download.
export const AptUnsigned = meta.story({
  args: { signingKeyId: null },
  beforeEach: ({ msw }) => {
    msw.use(indexHandler(null));
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByText(m.distributionUseUnsignedDeb())).toBeVisible();
    await expect(canvas.getByText(/Trusted: yes/, { selector: "pre" })).toBeVisible();
    await expect(
      canvas.queryByRole("button", { name: m.distributionUseCopyCommand() }),
    ).not.toBeInTheDocument();
  },
});

// dnf (and yum) and zypper for a signed rpm repository.
export const Rpm = meta.story({
  args: { repositoryName: "internal-el9", format: "rpm" as const, distribution: "el9" },
  play: async ({ canvas }) => {
    await expect(
      canvas.getByRole("heading", { level: 3, name: m.distributionUseDnf() }),
    ).toBeVisible();
    await expect(
      canvas.getByRole("heading", { level: 3, name: m.distributionUseZypper() }),
    ).toBeVisible();
    await expect(
      canvas.getByRole("button", {
        name: m.distributionUseCopyFile({ path: "/etc/zypp/credentials.d/internal-el9-el9" }),
      }),
    ).toBeVisible();
  },
});

// An unsigned rpm repository: the clients don't check its index, which a warning explains.
export const RpmUnsigned = meta.story({
  args: {
    repositoryName: "internal-el9",
    format: "rpm" as const,
    distribution: "el9",
    signingKeyId: null,
  },
  beforeEach: ({ msw }) => {
    msw.use(indexHandler(null));
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByText(m.distributionUseUnsignedRpm())).toBeVisible();
  },
});

// The texts in German, with the placeholder for the API key in German too.
export const German = meta.story({
  globals: { locale: "de" },
  play: async ({ canvas }) => {
    await expect(canvas.getByText(m.distributionUseIntro({}, { locale: "de" }))).toBeVisible();
    await expect(canvas.getByText(/password <API-Schlüssel>/)).toBeVisible();
  },
});
