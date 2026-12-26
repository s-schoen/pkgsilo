import { delay, http, HttpResponse } from "msw";
import { useState } from "react";
import { expect, fn, screen, waitFor, within } from "storybook/test";

import preview from "#.storybook/preview";
import { Button } from "@/components/ui/button";
import { Toaster, toastQueue } from "@/components/ui/toast";
import { PublishPackagesDialog } from "@/features/packages/components/publish-packages-dialog.tsx";
import { m } from "@/paraglide/messages.js";

import type { PackageResponse } from "@/api/gen/client/model/packageResponse.ts";
import type { UpdatePublicationsRequest } from "@/api/gen/client/model/updatePublicationsRequest.ts";
import type { ComponentProps } from "react";

const text = { open: "Open" };

const repositoryId = "00000000-0000-4000-8000-000000000401";

const hello: PackageResponse = {
  id: "00000000-0000-4000-8000-000000000501",
  name: "hello",
  version: "2.10-3",
  architecture: "amd64",
  distributions: ["testing"],
};

const tool: PackageResponse = {
  id: "00000000-0000-4000-8000-000000000502",
  name: "tool",
  version: "1.4.0-1",
  architecture: "all",
  distributions: ["stable", "testing"],
};

// The changes that the story's API received.
const received: Array<unknown> = [];

function publishBody(distribution: string): UpdatePublicationsRequest {
  return { distribution, publish: [hello.id, tool.id] };
}

// Answers the changes with 204, or with a problem of this status and type and with these members of
// its own, and records them.
function updatePublications(status = 204, type = "about:blank", members: object = {}) {
  return http.post("/api/v1/repositories/:id/packages/publications", async ({ request }) => {
    received.push(await request.json());
    return status === 204
      ? new HttpResponse(null, { status })
      : HttpResponse.json(
          { type, title: "Problem", status, ...members },
          { status, headers: { "Content-Type": "application/problem+json" } },
        );
  });
}

// Never answers the changes.
function pendingPublications() {
  return http.post("/api/v1/repositories/:id/packages/publications", async () => {
    await delay("infinite");
    return new HttpResponse(null, { status: 500 });
  });
}

// The dialog, open at first, and a button that opens it again, as the list's action does.
function OpenDialog(props: Omit<ComponentProps<typeof PublishPackagesDialog>, "isOpen">) {
  const [isOpen, setOpen] = useState(true);
  return (
    <>
      <Button
        onPress={() => {
          setOpen(true);
        }}
      >
        {text.open}
      </Button>
      <PublishPackagesDialog
        {...props}
        isOpen={isOpen}
        onOpenChange={(open) => {
          setOpen(open);
          props.onOpenChange(open);
        }}
      />
      <Toaster />
    </>
  );
}

const meta = preview.meta({
  component: PublishPackagesDialog,
  args: {
    repositoryId,
    packages: [hello, tool],
    distributions: ["stable", "unstable"],
    isOpen: true,
    onOpenChange: fn(),
  },
  render: (args) => <OpenDialog {...args} />,
  // The queue is the app's, which outlives a story.
  beforeEach: ({ msw }) => {
    received.length = 0;
    toastQueue.clear();
    msw.use(updatePublications());
  },
});

// The dialog, once it has entered: it fades in.
async function shownDialog(title = m.packagesPublishTitle({ count: 2 })) {
  const dialog = await screen.findByRole("dialog", { name: title });
  await waitFor(async () => {
    await expect(dialog).toBeVisible();
  });
  return dialog;
}

type Clicks = { click: (element: HTMLElement) => Promise<void> };

function distributionSelect() {
  return screen.getByRole("button", { name: new RegExp(m.packagesPublishDistribution()) });
}

async function choose(userEvent: Clicks, distribution: string) {
  await userEvent.click(distributionSelect());
  await userEvent.click(await screen.findByRole("option", { name: distribution }));
  await waitFor(async () => {
    await expect(screen.queryByRole("listbox")).toBeNull();
  });
}

function submitButton(label = m.packagePublish()) {
  return screen.getByRole("button", { name: label });
}

async function publishInto(userEvent: Clicks, distribution: string) {
  await shownDialog();
  await choose(userEvent, distribution);
  await userEvent.click(submitButton());
}

async function expectClosed() {
  await waitFor(async () => {
    await expect(screen.queryByRole("dialog")).toBeNull();
  });
}

// The user chooses a distribution, reads how many of the packages it holds already, and publishes
// them all in one request; a toast says so, and the dialog closes.
export const Publish = meta.story({
  play: async ({ args, userEvent }) => {
    await shownDialog();
    await choose(userEvent, "stable");
    await expect(screen.getByText(m.packagesPublishHeld({ held: 1, count: 2 }))).toBeVisible();
    await userEvent.click(submitButton());

    await expect(
      await screen.findByText(m.packagesPublished({ count: 2, distribution: "stable" })),
    ).toBeVisible();
    await expectClosed();
    await expect(received).toEqual([publishBody("stable")]);
    await expect(args.onOpenChange).toHaveBeenCalledWith(false);
  },
});

// From a distribution's page, the dialog says that the packages stay there.
export const Promote = meta.story({
  args: { source: "testing" },
  play: async ({ userEvent }) => {
    const dialog = await shownDialog(m.packagesPromoteTitle({ count: 2, distribution: "testing" }));
    await expect(
      within(dialog).getByText(m.packagesPromoteHint({ count: 2, distribution: "testing" })),
    ).toBeVisible();
    await choose(userEvent, "unstable");
    await userEvent.click(submitButton(m.packagesPromote()));

    await expect(
      await screen.findByText(m.packagesPublished({ count: 2, distribution: "unstable" })),
    ).toBeVisible();
    await expect(received).toEqual([publishBody("unstable")]);
  },
});

// A single package is named in the toast.
export const One = meta.story({
  args: { packages: [hello] },
  play: async ({ userEvent }) => {
    await shownDialog(m.packagesPublishTitle({ count: 1 }));
    await choose(userEvent, "stable");
    await userEvent.click(submitButton());

    await expect(
      await screen.findByText(m.packagePublished({ name: "hello 2.10-3", distribution: "stable" })),
    ).toBeVisible();
  },
});

// The dialog sends nothing without a distribution.
export const Required = meta.story({
  play: async ({ userEvent }) => {
    await shownDialog();
    await userEvent.click(submitButton());

    await expect(await screen.findByText(m.packagesPublishDistributionRequired())).toBeVisible();
    await expect(received).toEqual([]);
  },
});

// Cancel closes the dialog without a publish; opened again, no distribution is chosen.
export const Cancel = meta.story({
  play: async ({ args, canvas, userEvent }) => {
    await shownDialog();
    await choose(userEvent, "stable");
    await userEvent.click(screen.getByRole("button", { name: m.cancel() }));
    await expectClosed();
    await expect(args.onOpenChange).toHaveBeenCalledWith(false);
    await expect(received).toEqual([]);

    await userEvent.click(canvas.getByRole("button", { name: text.open }));
    await shownDialog();
    await expect(distributionSelect()).toHaveTextContent(m.packagesPublishDistributionChoose());
  },
});

// While the packages are published, the button shows a spinner, and nothing closes the dialog.
export const Publishing = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(pendingPublications());
  },
  play: async ({ userEvent }) => {
    await publishInto(userEvent, "stable");

    await waitFor(async () => {
      await expect(submitButton()).toHaveAttribute("data-pending");
    });
    await expect(screen.getByRole("button", { name: m.cancel() })).toBeDisabled();
    await userEvent.keyboard("{Escape}");
    await expect(
      screen.getByRole("dialog", { name: m.packagesPublishTitle({ count: 2 }) }),
    ).toBeVisible();
  },
});

// A denied publish shows above the field; the dialog stays, with the distribution.
export const Forbidden = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(updatePublications(403));
  },
  play: async ({ userEvent }) => {
    await publishInto(userEvent, "stable");

    const dialog = await shownDialog();
    await expect(await within(dialog).findByRole("alert")).toHaveTextContent(
      m.packagesPublishForbidden({ count: 2, distribution: "stable" }),
    );
    await expect(distributionSelect()).toHaveTextContent("stable");
  },
});

// A distribution that's gone is no longer chosen, and the user can choose another one.
export const DistributionMissing = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(updatePublications(404, "https://pkgsilo/problems/distribution-not-found"));
  },
  play: async ({ msw, userEvent }) => {
    await publishInto(userEvent, "stable");

    const dialog = await shownDialog();
    await expect(await within(dialog).findByRole("alert")).toHaveTextContent(
      m.packagePublishDistributionMissing({ distribution: "stable" }),
    );
    await waitFor(async () => {
      await expect(distributionSelect()).toHaveTextContent(m.packagesPublishDistributionChoose());
    });

    msw.use(updatePublications());
    await choose(userEvent, "unstable");
    await userEvent.click(submitButton());
    await expectClosed();
    await expect(received).toEqual([publishBody("stable"), publishBody("unstable")]);
  },
});

// A package that's gone closes the dialog, since the same packages would fail again.
export const PackageMissing = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(updatePublications(404, "https://pkgsilo/problems/package-not-found"));
  },
  play: async ({ userEvent }) => {
    await publishInto(userEvent, "stable");

    await expect(await screen.findByText(m.packagesPublishPackageMissing())).toBeVisible();
    await expectClosed();
  },
});

// An expired signing key can't sign the distribution's new index.
export const SigningKeyExpired = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(updatePublications(422, "https://pkgsilo/problems/signing-key-expired"));
  },
  play: async ({ userEvent }) => {
    await publishInto(userEvent, "stable");

    const dialog = await shownDialog();
    await expect(await within(dialog).findByRole("alert")).toHaveTextContent(
      m.packagesPublishKeyExpired(),
    );
  },
});

// A version that the distribution wouldn't keep shows above the field, with the package and the
// limit; the dialog stays, with the distribution.
export const VersionTooOld = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(
      updatePublications(409, "https://pkgsilo/problems/version-too-old", {
        name: tool.name,
        version: tool.version,
        distribution: "stable",
        maxVersions: 1,
      }),
    );
  },
  play: async ({ userEvent }) => {
    await publishInto(userEvent, "stable");

    const dialog = await shownDialog();
    await expect(await within(dialog).findByRole("alert")).toHaveTextContent(
      m.packagePublishTooOld({ name: "tool 1.4.0-1", distribution: "stable", count: 1 }),
    );
    await expect(distributionSelect()).toHaveTextContent("stable");
  },
});

// Any other failure shows above the field too.
export const Failed = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(updatePublications(500));
  },
  play: async ({ userEvent }) => {
    await publishInto(userEvent, "stable");

    const dialog = await shownDialog();
    await expect(await within(dialog).findByRole("alert")).toHaveTextContent(
      m.packagesPublishFailed({ distribution: "stable" }),
    );
  },
});

// The failure of the last publish is gone while the next one runs.
export const Retry = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(updatePublications(500));
  },
  play: async ({ msw, userEvent }) => {
    await publishInto(userEvent, "stable");
    const dialog = await shownDialog();
    await expect(await within(dialog).findByRole("alert")).toBeInTheDocument();

    msw.use(pendingPublications());
    await userEvent.click(submitButton());
    await waitFor(async () => {
      await expect(submitButton()).toHaveAttribute("data-pending");
    });
    await expect(within(dialog).queryByRole("alert")).toBeNull();
  },
});

// A session that has ended (401) shows nothing here, since the app leads to the sign-in page.
export const Unauthorized = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(updatePublications(401));
  },
  play: async ({ userEvent }) => {
    await publishInto(userEvent, "stable");

    await waitFor(async () => {
      await expect(received).toEqual([publishBody("stable")]);
      await expect(screen.getByRole("button", { name: m.cancel() })).toBeEnabled();
    });
    const dialog = await shownDialog();
    await expect(within(dialog).queryByRole("alert")).toBeNull();
    await expect(
      screen.queryByText(m.packagesPublished({ count: 2, distribution: "stable" })),
    ).toBeNull();
  },
});

// In German.
export const German = meta.story({
  args: { source: "testing" },
  globals: { locale: "de" },
  play: async () => {
    const dialog = await shownDialog(
      m.packagesPromoteTitle({ count: 2, distribution: "testing" }, { locale: "de" }),
    );
    await expect(
      within(dialog).getByRole("button", { name: m.packagesPromote({}, { locale: "de" }) }),
    ).toBeVisible();
  },
});
