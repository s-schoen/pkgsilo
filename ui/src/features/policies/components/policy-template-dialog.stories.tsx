import { http, HttpResponse } from "msw";
import { Suspense, useState } from "react";
import { expect, fn, screen, waitFor, within } from "storybook/test";

import preview from "#.storybook/preview";
import { getListGroupsMockHandler } from "@/api/gen/client/groups/groups.msw.ts";
import { getListIdentitiesMockHandler } from "@/api/gen/client/identities/identities.msw.ts";
import {
  getListRepositoriesMockHandler,
  getListRepositoryDistributionsMockHandler,
} from "@/api/gen/client/repositories/repositories.msw.ts";
import { Button } from "@/components/ui/button";
import { PolicyTemplateDialog } from "@/features/policies/components/policy-template-dialog.tsx";
import { fillPolicyTemplate } from "@/features/policies/utils/policy-templates.ts";
import { m } from "@/paraglide/messages.js";
import { permissions, signedIn } from "@/test/session.ts";

import type { GroupResponse } from "@/api/gen/client/model/groupResponse.ts";
import type { IdentityResponse } from "@/api/gen/client/model/identityResponse.ts";
import type { RepositoryResponse } from "@/api/gen/client/model/repositoryResponse.ts";
import type { ComponentProps } from "react";

const text = { open: "Open" };

const internal = {
  id: "00000000-0000-4000-8000-000000000401",
  name: "internal",
  allowedActions: ["repository:readDistributions"],
} satisfies RepositoryResponse;
const nightly = {
  id: "00000000-0000-4000-8000-000000000402",
  name: "nightly",
  allowedActions: ["repository:readDistributions"],
} satisfies RepositoryResponse;
// The actor may not read its distributions.
const secret = {
  id: "00000000-0000-4000-8000-000000000403",
  name: "secret",
  allowedActions: [],
} satisfies RepositoryResponse;

const buildBot = {
  id: "00000000-0000-4000-8000-000000000003",
  username: "build-bot",
  displayName: "Build Bot",
} satisfies IdentityResponse;
const web = {
  id: "00000000-0000-4000-8000-000000000004",
  username: "web-01",
} satisfies IdentityResponse;
const builders = {
  id: "00000000-0000-4000-8000-000000000101",
  name: "Builders",
} satisfies GroupResponse;

function page<Row>(data: Array<Row>) {
  return { data, pagination: { offset: 0, limit: 100, nextOffset: null } };
}

function failing(path: string) {
  return http.get(path, () =>
    HttpResponse.json(
      { type: "about:blank", title: "Problem", status: 500 },
      { status: 500, headers: { "Content-Type": "application/problem+json" } },
    ),
  );
}

// The dialog, open at first, and a button that opens it again, as the page's does.
function OpenDialog(props: Omit<ComponentProps<typeof PolicyTemplateDialog>, "isOpen">) {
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
      <PolicyTemplateDialog
        {...props}
        isOpen={isOpen}
        onOpenChange={(open) => {
          setOpen(open);
          props.onOpenChange(open);
        }}
      />
    </>
  );
}

const meta = preview.meta({
  component: PolicyTemplateDialog,
  args: { isOpen: true, onOpenChange: fn(), onInsert: fn() },
  // The app loads the permissions before any page; here, the dialog waits for them.
  render: (args) => (
    <Suspense>
      <OpenDialog {...args} />
    </Suspense>
  ),
  beforeEach: ({ msw }) => {
    msw.use(
      ...signedIn(),
      getListRepositoriesMockHandler(page([nightly, internal, secret])),
      http.get("/api/v1/repositories/:id/distributions", ({ params }) =>
        HttpResponse.json(
          page(
            (params.id === internal.id ? ["stable", "testing"] : ["daily"]).map((name) => ({
              name,
            })),
          ),
        ),
      ),
      getListIdentitiesMockHandler(page([web, buildBot])),
      getListGroupsMockHandler(page([builders])),
    );
  },
});

type UserEvent = {
  type: (element: Element, text: string) => Promise<void>;
  click: (element: Element) => Promise<void>;
};

// The dialog, once it has entered: it fades in.
async function shownDialog(title = m.policyTemplateUse()) {
  const dialog = await screen.findByRole("dialog", { name: title });
  await waitFor(async () => {
    await expect(dialog).toBeVisible();
  });
  return dialog;
}

function templateSelect() {
  return screen.getByRole("button", { name: new RegExp(`${m.policyTemplate()}$`) });
}

async function pickTemplate(userEvent: UserEvent, name: string) {
  await userEvent.click(templateSelect());
  await userEvent.click(await screen.findByRole("option", { name }));
}

async function pick(userEvent: UserEvent, label: string, search: string, name: string) {
  await userEvent.type(await screen.findByRole("combobox", { name: label }), search);
  await userEvent.click(await screen.findByRole("option", { name }));
}

async function pickRepository(userEvent: UserEvent, name: string) {
  await pick(userEvent, m.policyTemplateRepository(), name, name);
}

async function check(userEvent: UserEvent, name: string) {
  await userEvent.click(await screen.findByRole("checkbox", { name }));
}

function insertButton() {
  return screen.getByRole("button", { name: m.policyTemplateInsert() });
}

async function gone() {
  await waitFor(async () => {
    await expect(screen.queryByRole("dialog")).toBeNull();
  });
}

// The CI template for an identity: its description names what the policy can't prevent.
export const Publish = meta.story({
  play: async ({ args, userEvent }) => {
    await shownDialog();
    await pickTemplate(userEvent, m.policyTemplatePublish());
    await expect(screen.getByText(m.policyTemplatePublishDescription())).toBeVisible();
    await expect(screen.queryByText(m.policyTemplatePublicWarning())).toBeNull();
    await pick(userEvent, m.policyTemplatePrincipal(), "@build", "Build Bot @build-bot");
    await pickRepository(userEvent, internal.name);
    // In the order of the repository, whatever the order of the clicks.
    await check(userEvent, "testing");
    await check(userEvent, "stable");
    await userEvent.click(insertButton());

    await gone();
    await waitFor(async () => {
      await expect(args.onInsert).toHaveBeenCalledWith(
        fillPolicyTemplate({
          template: "publish",
          principal: { type: "Identity", id: buildBot.id, name: buildBot.username },
          repository: { id: internal.id, name: internal.name },
          distributions: ["stable", "testing"],
        }),
      );
    });
  },
});

// The public template warns, and has no field for whom it's for.
export const Public = meta.story({
  play: async ({ args, userEvent }) => {
    await shownDialog();
    await pickTemplate(userEvent, m.policyTemplatePublic());
    await expect(screen.getByText(m.policyTemplatePublicWarning())).toBeVisible();
    await expect(screen.getByText(m.policyTemplatePublicDescription())).toBeVisible();
    await expect(screen.queryByRole("combobox", { name: m.policyTemplatePrincipal() })).toBeNull();
    await pickRepository(userEvent, internal.name);
    await check(userEvent, "stable");
    await userEvent.click(insertButton());

    await gone();
    await waitFor(async () => {
      await expect(args.onInsert).toHaveBeenCalledWith(
        fillPolicyTemplate({
          template: "public",
          repository: { id: internal.id, name: internal.name },
          distributions: ["stable"],
        }),
      );
    });
  },
});

// The pull template for a group, whose option says that it's one.
export const Pull = meta.story({
  play: async ({ args, userEvent }) => {
    await shownDialog();
    await pickTemplate(userEvent, m.policyTemplatePull());
    await expect(screen.getByText(m.policyTemplatePullDescription())).toBeVisible();
    await pick(
      userEvent,
      m.policyTemplatePrincipal(),
      "build",
      `${builders.name} ${m.policyTemplatePrincipalGroup()}`,
    );
    await pickRepository(userEvent, internal.name);
    await check(userEvent, m.policyTemplateDistributionsAll());
    await userEvent.click(insertButton());

    await gone();
    await waitFor(async () => {
      await expect(args.onInsert).toHaveBeenCalledWith(
        fillPolicyTemplate({
          template: "pull",
          principal: { type: "Group", ...builders },
          repository: { id: internal.id, name: internal.name },
          distributions: "all",
        }),
      );
    });
  },
});

// All distributions and the single ones exclude each other.
export const ExclusiveDistributions = meta.story({
  play: async ({ userEvent }) => {
    await shownDialog();
    await pickTemplate(userEvent, m.policyTemplatePublic());
    await pickRepository(userEvent, internal.name);
    await check(userEvent, "stable");
    await check(userEvent, "testing");
    const all = screen.getByRole("checkbox", { name: m.policyTemplateDistributionsAll() });
    await userEvent.click(all);
    await expect(all).toBeChecked();
    await expect(screen.getByRole("checkbox", { name: "stable" })).not.toBeChecked();
    await expect(screen.getByRole("checkbox", { name: "testing" })).not.toBeChecked();

    await check(userEvent, "testing");
    await expect(all).not.toBeChecked();
    await expect(screen.getByRole("checkbox", { name: "testing" })).toBeChecked();
  },
});

// Another template keeps the values that both have; another repository clears the distributions.
export const Changes = meta.story({
  play: async ({ userEvent }) => {
    await shownDialog();
    await pickTemplate(userEvent, m.policyTemplatePublish());
    await pick(userEvent, m.policyTemplatePrincipal(), "web", web.username);
    await pickRepository(userEvent, internal.name);
    await check(userEvent, "stable");

    await pickTemplate(userEvent, m.policyTemplatePull());
    await expect(screen.getByRole("combobox", { name: m.policyTemplatePrincipal() })).toHaveValue(
      web.username,
    );
    const repository = screen.getByRole("combobox", { name: m.policyTemplateRepository() });
    await expect(repository).toHaveValue(internal.name);
    await expect(screen.getByRole("checkbox", { name: "stable" })).toBeChecked();

    await check(userEvent, m.policyTemplateDistributionsAll());
    await userEvent.clear(repository);
    await pickRepository(userEvent, nightly.name);
    await expect(await screen.findByRole("checkbox", { name: "daily" })).not.toBeChecked();
    await expect(
      screen.getByRole("checkbox", { name: m.policyTemplateDistributionsAll() }),
    ).not.toBeChecked();
    await expect(screen.queryByRole("checkbox", { name: "stable" })).toBeNull();
  },
});

// Insert says on each field what's missing.
export const Required = meta.story({
  play: async ({ args, userEvent }) => {
    await shownDialog();
    await userEvent.click(insertButton());
    await expect(await screen.findByText(m.policyTemplateRequired())).toBeVisible();

    await pickTemplate(userEvent, m.policyTemplatePublish());
    await expect(screen.queryByText(m.policyTemplateRequired())).toBeNull();
    await waitFor(async () => {
      await expect(
        screen.getByRole("combobox", { name: m.policyTemplatePrincipal() }),
      ).toHaveAccessibleDescription(m.policyTemplatePrincipalRequired());
    });
    await expect(
      screen.getByRole("combobox", { name: m.policyTemplateRepository() }),
    ).toHaveAccessibleDescription(m.policyTemplateRepositoryRequired());

    await pickRepository(userEvent, internal.name);
    await expect(await screen.findByText(m.policyTemplateDistributionsRequired())).toBeVisible();
    await expect(args.onInsert).not.toHaveBeenCalled();
  },
});

// Insert after some fields are filled in says what's missing: it isn't disabled beforehand. A template
// without the field that's missing can be inserted.
export const PartlyRequired = meta.story({
  play: async ({ args, userEvent }) => {
    await shownDialog();
    await pickTemplate(userEvent, m.policyTemplatePublish());
    await pickRepository(userEvent, internal.name);
    await userEvent.click(insertButton());

    await expect(await screen.findByText(m.policyTemplatePrincipalRequired())).toBeVisible();
    await expect(screen.getByText(m.policyTemplateDistributionsRequired())).toBeVisible();
    await expect(args.onInsert).not.toHaveBeenCalled();

    await pickTemplate(userEvent, m.policyTemplatePublic());
    await check(userEvent, "stable");
    await userEvent.click(insertButton());
    await waitFor(async () => {
      await expect(args.onInsert).toHaveBeenCalledOnce();
    });
  },
});

// A repository whose distributions the actor may not read offers only all of them.
export const UnreadableDistributions = meta.story({
  play: async ({ userEvent }) => {
    await shownDialog();
    await pickTemplate(userEvent, m.policyTemplatePublic());
    await pickRepository(userEvent, secret.name);

    await expect(await screen.findAllByRole("checkbox")).toHaveLength(1);
    await expect(
      screen.getByRole("checkbox", { name: m.policyTemplateDistributionsAll() }),
    ).toBeVisible();
    await expect(screen.queryByText(m.policyTemplateDistributionsFailed())).toBeNull();
  },
});

// Without a repository, the dialog says so, and there's nothing to insert.
export const NoRepositories = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(getListRepositoriesMockHandler(page([])));
  },
  play: async ({ userEvent }) => {
    await shownDialog();
    await pickTemplate(userEvent, m.policyTemplatePublic());

    await expect(await screen.findByText(m.policyTemplateRepositoriesEmpty())).toBeVisible();
    await expect(insertButton()).toBeDisabled();
  },
});

// An actor who may list neither identities nor groups has nobody to pick; the dialog doesn't ask
// for the lists. The public template still works.
export const NoPrincipals = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(
      permissions(["repository:read", "policy:create:name", "policy:create:source"]),
      failing("/api/v1/identities"),
      failing("/api/v1/groups"),
    );
  },
  play: async ({ userEvent }) => {
    await shownDialog();
    await pickTemplate(userEvent, m.policyTemplatePull());
    await expect(await screen.findByText(m.policyTemplatePrincipalsEmpty())).toBeVisible();
    await expect(insertButton()).toBeDisabled();

    await pickTemplate(userEvent, m.policyTemplatePublic());
    await expect(screen.queryByText(m.policyTemplatePrincipalsEmpty())).toBeNull();
    await expect(insertButton()).toBeEnabled();
  },
});

// While a list loads, a spinner takes the place of its field.
export const Loading = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(http.get("/api/v1/repositories", () => new Promise<never>(() => {})));
  },
  play: async ({ userEvent }) => {
    await shownDialog();
    await pickTemplate(userEvent, m.policyTemplatePublic());

    await expect(await screen.findByRole("progressbar", { name: m.loading() })).toBeVisible();
    await expect(screen.queryByText(m.policyTemplateRepositoriesEmpty())).toBeNull();
    await expect(insertButton()).toBeDisabled();
  },
});

// Lists that fail to load say so, and load again from their button.
export const LoadFailed = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(failing("/api/v1/repositories"), failing("/api/v1/groups"));
  },
  play: async ({ msw, userEvent }) => {
    await shownDialog();
    await pickTemplate(userEvent, m.policyTemplatePublic());
    await expect(await screen.findByText(m.policyTemplateRepositoriesFailed())).toBeVisible();
    await expect(insertButton()).toBeDisabled();

    msw.use(getListRepositoriesMockHandler(page([internal])));
    await userEvent.click(screen.getByRole("button", { name: m.tryAgain() }));
    await pickRepository(userEvent, internal.name);
    await expect(screen.queryByText(m.policyTemplateRepositoriesFailed())).toBeNull();

    // The groups failed, but the identities are there to pick.
    await pickTemplate(userEvent, m.policyTemplatePull());
    await expect(await screen.findByText(m.policyTemplatePrincipalsFailed())).toBeVisible();
    await pick(userEvent, m.policyTemplatePrincipal(), "web", web.username);
  },
});

// The distributions fail to load: the button loads them again, and all of them can be picked.
export const DistributionsFailed = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(failing("/api/v1/repositories/:id/distributions"));
  },
  play: async ({ msw, userEvent }) => {
    await shownDialog();
    await pickTemplate(userEvent, m.policyTemplatePublic());
    await pickRepository(userEvent, internal.name);
    await expect(await screen.findByText(m.policyTemplateDistributionsFailed())).toBeVisible();
    await expect(
      screen.getByRole("checkbox", { name: m.policyTemplateDistributionsAll() }),
    ).toBeVisible();

    msw.use(getListRepositoryDistributionsMockHandler(page([{ name: "stable" }])));
    await userEvent.click(screen.getByRole("button", { name: m.tryAgain() }));
    await expect(await screen.findByRole("checkbox", { name: "stable" })).toBeVisible();
    await expect(screen.queryByText(m.policyTemplateDistributionsFailed())).toBeNull();
  },
});

// Cancel inserts nothing; the dialog opens again with nothing picked.
export const Cancel = meta.story({
  play: async ({ args, canvas, userEvent }) => {
    await shownDialog();
    await pickTemplate(userEvent, m.policyTemplatePublic());
    await pickRepository(userEvent, internal.name);
    await userEvent.click(screen.getByRole("button", { name: m.cancel() }));
    await gone();
    await expect(args.onInsert).not.toHaveBeenCalled();

    await userEvent.click(canvas.getByRole("button", { name: text.open }));
    await shownDialog();
    await expect(templateSelect()).toHaveTextContent(m.policyTemplatePlaceholder());
  },
});

// The dialog's texts in German; the Cedar stays in English.
export const German = meta.story({
  globals: { locale: "de" },
  play: async ({ args, userEvent }) => {
    await shownDialog(m.policyTemplateUse({}, { locale: "de" }));
    await pickTemplate(userEvent, m.policyTemplatePublic({}, { locale: "de" }));
    await expect(
      screen.getByText(m.policyTemplatePublicWarning({}, { locale: "de" })),
    ).toBeVisible();
    await pickRepository(userEvent, internal.name);
    await check(userEvent, m.policyTemplateDistributionsAll({}, { locale: "de" }));
    const dialog = screen.getByRole("dialog");
    await userEvent.click(
      within(dialog).getByRole("button", { name: m.policyTemplateInsert({}, { locale: "de" }) }),
    );

    await waitFor(async () => {
      await expect(args.onInsert).toHaveBeenCalledWith({
        name: "public-internal",
        source: expect.stringMatching(/^\/\/ Anyone may pull internal: all distributions\n/),
      });
    });
  },
});
