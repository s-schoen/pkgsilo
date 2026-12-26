import { delay, http, HttpResponse } from "msw";
import { useState } from "react";
import { expect, fn, screen, waitFor, within } from "storybook/test";

import preview from "#.storybook/preview";
import { Button } from "@/components/ui/button";
import { Toaster, toastQueue } from "@/components/ui/toast";
import { UploadPackageDialog } from "@/features/packages/components/upload-package-dialog.tsx";
import { m } from "@/paraglide/messages.js";

import type { PackageResponse } from "@/api/gen/client/model/packageResponse.ts";
import type { ComponentProps } from "react";

const text = { open: "Open" };

const repositoryId = "00000000-0000-4000-8000-000000000401";

const hello: PackageResponse = {
  id: "00000000-0000-4000-8000-000000000501",
  name: "hello",
  version: "2.10-3",
  architecture: "amd64",
  allowedActions: ["package:delete", "package:download"],
};

const file = new File(["!<arch>\ndebian-binary"], "hello_2.10-3_amd64.deb");

// The uploads that the story's handler received.
type Received = { contentType: string | null; distributions: Array<string>; size: number };
const received: Array<Received> = [];

function problem(status: number, type = "about:blank", detail?: string) {
  return HttpResponse.json(
    { type, title: "Problem", status, detail },
    { status, headers: { "Content-Type": "application/problem+json" } },
  );
}

// Each problem answers one upload only, since a response's body can be read once.
type Answer = { status: 200 | 201 } | { problem: Response };

// Answers each upload with the next of these answers, the last one for the rest: a status with
// hello, or a problem; and records it.
function uploadPackage(...answers: Array<Answer>) {
  return http.post("/api/v1/repositories/:id/packages", async ({ request }) => {
    received.push({
      contentType: request.headers.get("Content-Type"),
      distributions: new URL(request.url).searchParams.getAll("distribution"),
      size: (await request.arrayBuffer()).byteLength,
    });
    const answer = answers[Math.min(received.length, answers.length) - 1] ?? { status: 201 };
    return "problem" in answer
      ? answer.problem
      : HttpResponse.json({ data: hello }, { status: answer.status });
  });
}

// Answers the repository's distributions with these names, or with those that names returns at the
// time.
function listDistributions(names: Array<string> | (() => Array<string>)) {
  return http.get("/api/v1/repositories/:id/distributions", () =>
    HttpResponse.json({
      data: (typeof names === "function" ? names() : names).map((name) => ({
        name,
        createdAt: new Date().toISOString(),
      })),
      pagination: { offset: 0, limit: 100, nextOffset: null },
    }),
  );
}

function distributionNotFound() {
  return problem(404, "https://pkgsilo/problems/distribution-not-found");
}

function versionTooOld() {
  return HttpResponse.json(
    {
      type: "https://pkgsilo/problems/version-too-old",
      title: "Version too old",
      status: 409,
      name: hello.name,
      version: hello.version,
      distribution: "testing",
      maxVersions: 3,
    },
    { status: 409, headers: { "Content-Type": "application/problem+json" } },
  );
}

// The dialog, open at first, and a button that opens it again, as the packages tab's does.
function OpenDialog(props: Omit<ComponentProps<typeof UploadPackageDialog>, "isOpen">) {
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
      <UploadPackageDialog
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
  component: UploadPackageDialog,
  args: {
    repositoryId,
    format: "deb" as const,
    canReadDistributions: true,
    isOpen: true,
    onOpenChange: fn(),
  },
  render: (args) => <OpenDialog {...args} />,
  // The queue is the app's, which outlives a story.
  beforeEach: ({ msw }) => {
    received.length = 0;
    toastQueue.clear();
    msw.use(
      uploadPackage(),
      listDistributions(["stable", "testing"]),
      http.get("/api/v1/repositories/:id/packages", () =>
        HttpResponse.json({ data: [], pagination: { offset: 0, limit: 100, nextOffset: null } }),
      ),
    );
  },
});

// The dialog, once it has entered: it fades in.
async function shownDialog(title = m.packageUpload()) {
  const dialog = await screen.findByRole("dialog", { name: title });
  await waitFor(async () => {
    await expect(dialog).toBeVisible();
  });
  return dialog;
}

function fileInput() {
  return screen.getByLabelText(m.packageUploadFile(), { selector: "input" });
}

function fileButton() {
  return screen.getByRole("button", {
    name: `${m.packageUploadFile()} ${m.fileFieldChoose()}`,
  });
}

function submitButton() {
  return screen.getByRole("button", { name: m.packageUploadSubmit() });
}

// Chooses the file, checks these distributions once they've loaded, and uploads.
async function uploadWith(
  userEvent: { upload: (input: HTMLElement, file: File) => Promise<void> } & {
    click: (element: HTMLElement) => Promise<void>;
  },
  distributions: Array<string> = [],
) {
  await shownDialog();
  await userEvent.upload(fileInput(), file);
  for (const name of distributions) {
    await userEvent.click(await screen.findByRole("checkbox", { name }));
  }
  await userEvent.click(submitButton());
}

// The user chooses a file and the distributions, and uploads: the file goes as the raw body with
// one distribution parameter each, a toast says so, and the dialog closes.
export const Upload = meta.story({
  play: async ({ args, userEvent }) => {
    await shownDialog();
    await expect(fileInput()).toHaveAttribute("accept", ".deb");
    await expect(
      await screen.findByRole("group", { name: m.packageUploadDistributions() }),
    ).toHaveAccessibleDescription(m.packageUploadDistributionsHint());

    await uploadWith(userEvent, ["stable", "testing"]);

    await expect(
      await screen.findByRole("alertdialog", { name: m.packageUploaded({ name: "hello 2.10-3" }) }),
    ).toBeVisible();
    await waitFor(async () => {
      await expect(screen.queryByRole("dialog")).toBeNull();
    });
    await expect(received).toEqual([
      {
        contentType: "application/octet-stream",
        distributions: ["stable", "testing"],
        size: file.size,
      },
    ]);
    await expect(args.onOpenChange).toHaveBeenCalledWith(false);
  },
});

// The dialog sends nothing without a file.
export const Required = meta.story({
  play: async ({ userEvent }) => {
    await shownDialog();
    await userEvent.click(submitButton());

    await waitFor(async () => {
      await expect(fileButton()).toHaveAccessibleDescription(
        expect.stringContaining(m.packageUploadFileRequired()),
      );
    });
    await expect(received).toEqual([]);
  },
});

// While the file uploads, the button shows a spinner, and nothing closes the dialog.
export const Uploading = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(
      http.post("/api/v1/repositories/:id/packages", async () => {
        await delay("infinite");
        return new HttpResponse(null, { status: 500 });
      }),
    );
  },
  play: async ({ userEvent }) => {
    await uploadWith(userEvent);

    await waitFor(async () => {
      await expect(submitButton()).toHaveAttribute("data-pending");
    });
    await expect(screen.getByRole("button", { name: m.cancel() })).toBeDisabled();
    await userEvent.keyboard("{Escape}");
    await expect(screen.getByRole("dialog", { name: m.packageUpload() })).toBeVisible();
  },
});

// Without distributions to read, the dialog offers none, and the upload names none.
export const WithoutDistributions = meta.story({
  args: { canReadDistributions: false },
  play: async ({ userEvent }) => {
    await uploadWith(userEvent);

    await expect(
      await screen.findByRole("alertdialog", { name: m.packageUploaded({ name: "hello 2.10-3" }) }),
    ).toBeVisible();
    await expect(screen.queryByRole("group", { name: m.packageUploadDistributions() })).toBeNull();
    await expect(received.map((upload) => upload.distributions)).toEqual([[]]);
  },
});

// Where the actor can't read the format, the picker offers both kinds of package.
export const AnyFormat = meta.story({
  args: { format: undefined },
  play: async () => {
    await shownDialog();
    await expect(fileInput()).toHaveAttribute("accept", ".deb,.rpm");
    await expect(fileButton()).toHaveAccessibleDescription(
      expect.stringContaining(m.packageUploadFileHintAny()),
    );
  },
});

// The same file again: the dialog closes, and the toast says that it was there already.
export const AlreadyUploaded = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(uploadPackage({ status: 200 }));
  },
  play: async ({ userEvent }) => {
    await uploadWith(userEvent);

    await expect(
      await screen.findByRole("alertdialog", {
        name: m.packageUploadExisted({ name: "hello 2.10-3" }),
      }),
    ).toBeVisible();
    await waitFor(async () => {
      await expect(screen.queryByRole("dialog")).toBeNull();
    });
  },
});

// The same file again, into distributions: the toast says that it's published in them.
export const AlreadyUploadedAndPublished = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(uploadPackage({ status: 200 }));
  },
  play: async ({ userEvent }) => {
    await uploadWith(userEvent, ["stable", "testing"]);

    await expect(
      await screen.findByRole("alertdialog", {
        name: m.packageUploadExistedPublished({
          name: "hello 2.10-3",
          distributions: "stable and testing",
        }),
      }),
    ).toBeVisible();
  },
});

// Other bytes under the same name, version and architecture show on the file; the dialog stays,
// with the file.
export const Exists = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(uploadPackage({ problem: problem(409, "https://pkgsilo/problems/package-exists") }));
  },
  play: async ({ userEvent }) => {
    await uploadWith(userEvent);

    await waitFor(async () => {
      await expect(fileButton()).toHaveAccessibleDescription(
        expect.stringContaining(m.packageUploadExists()),
      );
    });
    await expect(screen.getByText(file.name)).toBeVisible();
  },
});

// A file larger than the server takes shows on the file.
export const TooLarge = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(uploadPackage({ problem: problem(413, "https://pkgsilo/problems/package-too-large") }));
  },
  play: async ({ userEvent }) => {
    await uploadWith(userEvent);

    await expect(await screen.findByText(m.packageUploadTooLarge())).toBeVisible();
  },
});

// A file that isn't a package shows on the file, with the API's reason.
export const InvalidPackage = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(
      uploadPackage({
        problem: problem(422, "https://pkgsilo/problems/invalid-package", "not an ar archive"),
      }),
    );
  },
  play: async ({ userEvent }) => {
    await uploadWith(userEvent);

    await expect(
      await screen.findByText(m.packageUploadInvalid({ reason: "not an ar archive" })),
    ).toBeVisible();
  },
});

// A distribution that's gone shows on the distributions, which load again without it; once the user
// has checked them again, the next upload sends the checked distributions that are left.
export const DistributionMissing = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(
      uploadPackage({ problem: distributionNotFound() }, { status: 201 }),
      listDistributions(() => (received.length === 0 ? ["stable", "testing"] : ["stable"])),
    );
  },
  play: async ({ userEvent }) => {
    await uploadWith(userEvent, ["stable", "testing"]);

    await waitFor(async () => {
      await expect(screen.queryByRole("checkbox", { name: "testing" })).toBeNull();
    });
    await expect(
      screen.getByRole("group", { name: m.packageUploadDistributions() }),
    ).toHaveAccessibleDescription(expect.stringContaining(m.packageUploadDistributionMissing()));
    const stable = screen.getByRole("checkbox", { name: "stable" });
    await userEvent.click(stable);
    await userEvent.click(stable);
    await userEvent.click(submitButton());

    await waitFor(async () => {
      await expect(screen.queryByRole("dialog")).toBeNull();
    });
    await expect(received.map((upload) => upload.distributions)).toEqual([
      ["stable", "testing"],
      ["stable"],
    ]);
  },
});

// Once no distribution is left, the one that's gone shows above the fields, and the next upload
// sends none.
export const AllDistributionsMissing = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(
      uploadPackage({ problem: distributionNotFound() }, { status: 201 }),
      listDistributions(() => (received.length === 0 ? ["testing"] : [])),
    );
  },
  play: async ({ userEvent }) => {
    await uploadWith(userEvent, ["testing"]);

    await waitFor(async () => {
      await expect(
        screen.queryByRole("group", { name: m.packageUploadDistributions() }),
      ).toBeNull();
    });
    const dialog = await shownDialog();
    await expect(within(dialog).getByRole("alert")).toHaveTextContent(
      m.packageUploadDistributionMissing(),
    );
    await userEvent.click(submitButton());

    await waitFor(async () => {
      await expect(screen.queryByRole("dialog")).toBeNull();
    });
    await expect(received.map((upload) => upload.distributions)).toEqual([["testing"], []]);
  },
});

// A version that a distribution wouldn't keep shows on the distributions, with its limit; the dialog
// stays, and uploads a higher version once the user has chosen its file.
export const VersionTooOld = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(uploadPackage({ problem: versionTooOld() }, { status: 201 }));
  },
  play: async ({ userEvent }) => {
    await uploadWith(userEvent, ["stable", "testing"]);

    await waitFor(async () => {
      await expect(
        screen.getByRole("group", { name: m.packageUploadDistributions() }),
      ).toHaveAccessibleDescription(
        expect.stringContaining(
          m.packagePublishTooOld({ name: "hello 2.10-3", distribution: "testing", count: 3 }),
        ),
      );
    });
    await expect(screen.getByRole("dialog", { name: m.packageUpload() })).toBeVisible();

    await userEvent.upload(fileInput(), new File(["newer"], "hello_2.12-1_amd64.deb"));
    await userEvent.click(submitButton());

    await waitFor(async () => {
      await expect(screen.queryByRole("dialog")).toBeNull();
    });
    await expect(received.map((upload) => upload.distributions)).toEqual([
      ["stable", "testing"],
      ["stable", "testing"],
    ]);
  },
});

// A denied upload shows above the fields; the dialog stays, with the input.
export const Forbidden = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(uploadPackage({ problem: problem(403) }));
  },
  play: async ({ userEvent }) => {
    await uploadWith(userEvent, ["stable"]);

    const dialog = await shownDialog();
    await expect(await within(dialog).findByRole("alert")).toHaveTextContent(
      m.packageUploadForbidden(),
    );
    await expect(screen.getByRole("checkbox", { name: "stable" })).toBeChecked();
  },
});

// Any other failure shows above the fields too.
export const Failed = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(uploadPackage({ problem: problem(500) }));
  },
  play: async ({ userEvent }) => {
    await uploadWith(userEvent);

    const dialog = await shownDialog();
    await expect(await within(dialog).findByRole("alert")).toHaveTextContent(
      m.packageUploadFailed(),
    );
  },
});

// In German.
export const German = meta.story({
  globals: { locale: "de" },
  play: async () => {
    await shownDialog(m.packageUpload({}, { locale: "de" }));
    await expect(
      await screen.findByRole("group", {
        name: m.packageUploadDistributions({}, { locale: "de" }),
      }),
    ).toBeVisible();
  },
});
