import { expect, spyOn, within } from "storybook/test";

import preview from "#.storybook/preview";
import { getListIdentitiesMockHandler } from "@/api/gen/client/identities/identities.msw.ts";
import { PackageProperties } from "@/features/packages/components/package-properties.tsx";
import { m } from "@/paraglide/messages.js";

import type { PackageResponse } from "@/api/gen/client/model/packageResponse.ts";
import type { MockInstance } from "storybook/test";

const repositoryId = "00000000-0000-4000-8000-000000000401";

const ada = {
  id: "00000000-0000-4000-8000-000000000002",
  username: "ada",
  displayName: "Ada Lovelace",
};

const sha256 = "2c6bbc6f0b7b8c6b0ad3b1c9b9e4d7a3f5e2a1c0d9b8a7f6e5d4c3b2a1f0e9d8";

const hello: PackageResponse = {
  id: "00000000-0000-4000-8000-000000000501",
  name: "hello",
  version: "2.10-3",
  architecture: "amd64",
  filename: "hello_2.10-3_amd64.deb",
  size: 53_248,
  sha256,
  maintainer: "Santiago Vila <sanvila@debian.org>",
  homepage: "https://www.gnu.org/software/hello/",
  createdBy: ada.id,
  createdAt: new Date(Date.now() - 3 * 24 * 60 * 60 * 1000).toISOString(),
};

// The spy on the clipboard of the story's browser, which records what the copy button writes.
let writeText: MockInstance<Clipboard["writeText"]>;

const meta = preview.meta({
  component: PackageProperties,
  args: { repositoryId, pkg: hello, canDownload: true },
  beforeEach: ({ msw }) => {
    msw.use(
      getListIdentitiesMockHandler({
        data: [ada],
        pagination: { offset: 0, limit: 100, nextOffset: null },
      }),
    );
    writeText = spyOn(navigator.clipboard, "writeText").mockResolvedValue();
    return () => {
      writeText.mockRestore();
    };
  },
  decorators: [
    (Story) => (
      <div style={{ inlineSize: "20rem" }}>
        <Story />
      </div>
    ),
  ],
});

// The value of the property with this label.
function property(canvas: ReturnType<typeof within>, label: string) {
  const term = canvas
    .getAllByRole("term")
    .find((element: HTMLElement) => element.textContent === label);
  const row = term?.parentElement;
  if (row === undefined || row === null) {
    throw new Error(`no row for ${label}`);
  }
  return within(row).getByRole("definition");
}

// Every field, with the file's name as its download, the size in the locale's words and the
// homepage as a link that opens in a new tab.
export const Everything = meta.story({
  play: async ({ canvas }) => {
    await expect(canvas.getAllByRole("term").map((term) => term.textContent)).toEqual([
      m.packageArchitecture(),
      m.packageFilename(),
      m.packageSize(),
      m.packageSha256(),
      m.packageMaintainer(),
      m.packageHomepage(),
      m.packageCreatedBy(),
      m.packageCreatedAt(),
    ]);
    const download = canvas.getByRole("link", {
      name: m.packageDownload({ filename: "hello_2.10-3_amd64.deb" }),
    });
    await expect(download).toHaveAttribute(
      "href",
      `/api/v1/repositories/${repositoryId}/packages/${hello.id}/file`,
    );
    await expect(download).toHaveAttribute("download", "hello_2.10-3_amd64.deb");
    await expect(property(canvas, m.packageSize())).toHaveTextContent("53.2 kB");
    const homepage = canvas.getByRole("link", { name: "https://www.gnu.org/software/hello/" });
    await expect(homepage).toHaveAttribute("target", "_blank");
    await expect(homepage).toHaveAttribute("rel", "noreferrer");
    await expect(await canvas.findByText(ada.displayName)).toBeVisible();
  },
});

// The SHA-256 wraps within the sidebar, and its button copies it.
export const CopySha256 = meta.story({
  play: async ({ canvas, userEvent }) => {
    const value = property(canvas, m.packageSha256());
    await expect(value.scrollWidth).toBeLessThanOrEqual(value.clientWidth);

    await userEvent.click(canvas.getByRole("button", { name: m.packageSha256Copy() }));
    await expect(writeText).toHaveBeenCalledWith(sha256);
  },
});

// Without package:download, the file's name is text.
export const WithoutDownload = meta.story({
  args: { canDownload: false },
  play: async ({ canvas }) => {
    await expect(property(canvas, m.packageFilename())).toHaveTextContent("hello_2.10-3_amd64.deb");
    await expect(
      canvas.queryByRole("link", { name: /hello_2\.10-3_amd64\.deb/ }),
    ).not.toBeInTheDocument();
  },
});

// A homepage that isn't an http or https URL is text, not a link that could run a script; a
// maintainer that the file didn't state shows empty; the fields that the actor can't read are left
// out.
export const Sparse = meta.story({
  args: {
    pkg: { id: hello.id, architecture: "all", maintainer: "", homepage: "javascript:alert(1)" },
  },
  play: async ({ canvas }) => {
    await expect(canvas.getAllByRole("term").map((term) => term.textContent)).toEqual([
      m.packageArchitecture(),
      m.packageMaintainer(),
      m.packageHomepage(),
    ]);
    await expect(property(canvas, m.packageMaintainer())).toHaveTextContent(m.propertyEmpty());
    await expect(property(canvas, m.packageHomepage())).toHaveTextContent("javascript:alert(1)");
    await expect(canvas.queryByRole("link")).not.toBeInTheDocument();
  },
});

// The labels and the size in German.
export const German = meta.story({
  globals: { locale: "de" },
  play: async ({ canvas }) => {
    await expect(property(canvas, m.packageSize({}, { locale: "de" }))).toHaveTextContent(
      "53,2 kB",
    );
    await expect(
      canvas.getByRole("button", { name: m.packageSha256Copy({}, { locale: "de" }) }),
    ).toBeInTheDocument();
  },
});
