import { http, HttpResponse } from "msw";
import { Suspense, useState } from "react";
import { expect, fn, screen, waitFor } from "storybook/test";

import preview from "#.storybook/preview";
import { CedarEditor } from "@/features/policies/components/cedar-editor.tsx";
import { describeCedarAction } from "@/features/policies/utils/cedar-action-description.ts";
import everyConstruct from "@/features/policies/utils/cedar-syntax.cedar?raw";
import { m } from "@/paraglide/messages.js";
import {
  codeEditorHintTexts,
  codeEditorPointer,
  codeEditorProblemTexts,
  codeEditorText,
} from "@/test/code-editor.ts";
import { permissions, signedIn } from "@/test/session.ts";

import type { ComponentProps } from "react";

const builders = { id: "00000000-0000-4000-8000-000000000101", name: "Builders" };
const buildBot = {
  id: "00000000-0000-4000-8000-000000000003",
  username: "build-bot",
  displayName: "Build Bot",
};
const web = { id: "00000000-0000-4000-8000-000000000004", username: "web-01" };
const internal = {
  id: "00000000-0000-4000-8000-000000000401",
  name: "internal",
  allowedActions: ["repository:readDistributions"],
};
const releases = { id: "00000000-0000-4000-8000-000000000601", name: "releases" };
const auditing = { id: "00000000-0000-4000-8000-000000000301", name: "auditing" };
// The identity may not read its name.
const secret = { id: "00000000-0000-4000-8000-000000000402" };
const deletedId = "00000000-0000-4000-8000-000000000999";

const namingObjects = `permit (
  principal in Group::"${builders.id}",
  action in Action::"read",
  resource in Repository::"${internal.id}"
) when {
  principal != Identity::"${buildBot.id}" &&
  principal != Identity::"${web.id}" &&
  principal != Anonymous::"anonymous" &&
  resource != Policy::"${auditing.id}" &&
  resource != Policy::"00000000-0000-0000-0000-000000000000" &&
  resource != SigningKey::"${releases.id}" &&
  resource != Repository::"${secret.id}" &&
  resource != Repository::"${deletedId}"
};`;

const names = ["Builders", "internal", "Build Bot", "web-01", "auditing", "releases"];

// Answers the list at the path with these objects.
function list(path: string, data: Array<object>) {
  return http.get(`/api/v1/${path}`, () =>
    HttpResponse.json({ data, pagination: { offset: 0, limit: 100, nextOffset: null } }),
  );
}

// Holds the value, as a form does.
function StatefulCedarEditor({ value, onChange, ...props }: ComponentProps<typeof CedarEditor>) {
  const [current, setCurrent] = useState(value);
  return (
    <CedarEditor
      {...props}
      value={current}
      onChange={(changed) => {
        setCurrent(changed);
        onChange?.(changed);
      }}
    />
  );
}

// The color that a token of tokens.css has in the story's scheme.
function tokenColor(canvasElement: HTMLElement, token: string) {
  const probe = document.createElement("span");
  probe.style.color = `var(${token})`;
  canvasElement.append(probe);
  const { color } = getComputedStyle(probe);
  probe.remove();
  return color;
}

// Expects the highlighted token with exactly this text in the color of the token of tokens.css. It
// waits, since CodeMirror parses the end of a long source after it has rendered.
async function expectColor(canvasElement: HTMLElement, text: string, token: string) {
  const element = await waitFor(() => {
    const found = Array.from(canvasElement.querySelectorAll(".cm-line span")).find(
      (span) => span.textContent === text,
    );
    if (!found) {
      throw new Error(`No highlighted token ${text}.`);
    }
    return found;
  });
  await expect(getComputedStyle(element).color).toBe(tokenColor(canvasElement, token));
}

// Waits until the list takes keys, which CodeMirror allows only a moment after it opened.
async function openList() {
  await screen.findByRole("listbox", { name: m.codeEditorCompletions() });
  await new Promise((resolve) => setTimeout(resolve, 100));
}

// The suggestions in the list, each with what's dimmed beside it.
function optionTexts() {
  return screen.queryAllByRole("option").map((option) => option.textContent);
}

// Whether SuggestingLateObjects lets the groups load.
let areGroupsReleased = false;

const meta = preview.meta({
  component: CedarEditor,
  args: { label: "Source", value: everyConstruct, onChange: fn() },
  beforeEach: ({ msw }) => {
    msw.use(
      ...signedIn(),
      list("groups", [builders]),
      list("identities", [buildBot, web]),
      list("repositories", [internal, secret]),
      list("signing-keys", [releases]),
      list("policies", [auditing]),
    );
  },
  // Most sources here have a problem, whose underline comes once the play function has paused. The accessibility
  // check, which runs after this, fails if the text changes under it.
  afterEach: async ({ args }) => {
    if (args.isReadOnly !== true) {
      await new Promise((resolve) => setTimeout(resolve, 1100));
    }
  },
  // The app has loaded the permissions before the editor renders.
  render: (args) => (
    <Suspense>
      <StatefulCedarEditor {...args} />
    </Suspense>
  ),
});

// Every kind of token has its color.
export const Default = meta.story({
  play: async ({ args, canvas, canvasElement }) => {
    await canvas.findByRole("textbox", { name: args.label });

    await expectColor(canvasElement, "permit", "--color-syntax-keyword");
    await expectColor(canvasElement, '"admins"', "--color-syntax-string");
    await expectColor(canvasElement, "Group", "--color-syntax-type");
    await expectColor(canvasElement, "// End", "--color-syntax-comment");
    await expectColor(canvasElement, "principal", "--color-syntax-variable");
  },
});

export const ReadOnly = meta.story({
  args: { isReadOnly: true },
  play: async ({ args, canvas, canvasElement }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });

    await expect(editor).toHaveAttribute("aria-readonly", "true");
    await expectColor(canvasElement, "permit", "--color-syntax-keyword");
  },
});

// The colors follow the typing, and a new line starts below the text of the last one.
export const Typing = meta.story({
  args: { value: "" },
  play: async ({ args, canvas, canvasElement, userEvent }) => {
    await userEvent.click(await canvas.findByRole("textbox", { name: args.label }));
    await userEvent.keyboard("permit (principal, action, resource){Enter}  when {{{Enter}true");

    await expect(args.onChange).toHaveBeenLastCalledWith(
      "permit (principal, action, resource)\n  when {\n  true\n  }",
    );
    await expectColor(canvasElement, "true", "--color-syntax-keyword");
  },
});

// The skeleton of a statement, with the caret after principal, is one step of undo. From there on, the
// list opens for each part, once its first character is typed.
export const WritingStatement = meta.story({
  args: { value: "" },
  play: async ({ args, canvas, userEvent }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });
    await userEvent.type(editor, "per");
    await openList();
    await userEvent.keyboard("{Enter}");
    const skeleton = "permit (\n  principal,\n  action,\n  resource\n);";
    await expect(args.onChange).toHaveBeenLastCalledWith(skeleton);

    await userEvent.keyboard("{Control>}z{/Control}");
    await expect(codeEditorText(editor)).toBe("per");
    await userEvent.keyboard("m");
    await openList();
    await userEvent.keyboard("{Enter} =");
    await openList();
    // ==, and the types that a principal can have. Picking one opens the list of its objects.
    await userEvent.keyboard("{Enter}");
    await openList();
    await userEvent.keyboard("{Enter}");
    await screen.findByRole("option", { name: /Build Bot/ });
    await expect(args.onChange).toHaveBeenLastCalledWith(
      skeleton.replace("principal", 'principal == Identity::""'),
    );
    await userEvent.keyboard("a");
    await expect(args.onChange).toHaveBeenLastCalledWith(
      skeleton.replace("principal", 'principal == Identity::"a"'),
    );
  },
});

// Where a list goes on to the next line, Enter does that: no suggestion opens before anything is typed, nor
// stays once that's deleted again.
export const WritingListOverLines = meta.story({
  args: { value: "permit (principal, action", minLines: 16 },
  play: async ({ args, canvas, userEvent }) => {
    // Longer than the list takes to open after a key.
    const pause = () => new Promise((resolve) => setTimeout(resolve, 400));
    await userEvent.click(await canvas.findByRole("textbox", { name: args.label }));
    await userEvent.keyboard("{Control>}{End}{/Control} in [[");
    await pause();
    await expect(screen.queryByRole("listbox")).not.toBeInTheDocument();

    await userEvent.keyboard("{Enter}package:pub");
    await openList();
    await userEvent.keyboard("{Enter},");
    await pause();
    await userEvent.keyboard("{Enter}p");
    await openList();
    await userEvent.keyboard("{Backspace}");
    await pause();
    await expect(screen.queryByRole("listbox")).not.toBeInTheDocument();
    await userEvent.keyboard("{Enter}");
    await expect(args.onChange).toHaveBeenLastCalledWith(
      'permit (principal, action in [\nAction::"package:publish",\n\n\n]',
    );

    // On request, it still opens there.
    await userEvent.keyboard("{Control>} {/Control}");
    await openList();
    await userEvent.keyboard("{Escape}");
  },
});

// Typing a part of its id finds an action, and the info beside the list describes it. The list stays
// open for the look and the accessibility check.
export const SuggestingActions = meta.story({
  args: { value: "permit (principal, action", minLines: 16 },
  play: async ({ args, canvas, userEvent }) => {
    await userEvent.click(await canvas.findByRole("textbox", { name: args.label }));
    await userEvent.keyboard("{Control>}{End}{/Control} == pull");
    await openList();

    const option = screen.getByRole("option", { selected: true });
    await expect(option).toHaveTextContent("repository:pull");
    const description = describeCedarAction("repository:pull")?.map(({ text }) => text);
    await expect(screen.getByText(description?.join("") ?? "")).toBeVisible();
    await expect(option).toHaveAccessibleDescription(/Anonymous.*distribution/);
  },
});

// Groups come first, with the actions in them as the info.
export const SuggestingActionGroups = meta.story({
  parameters: {
    a11y: {
      config: {
        rules: [
          // The arrow keys scroll the list from the editor, which keeps the focus. axe knows that only
          // of a combobox, which has a single line.
          { id: "scrollable-region-focusable", selector: ":not([role=listbox])" },
        ],
      },
    },
  },
  args: { value: "permit (principal, action", minLines: 16 },
  play: async ({ args, canvas, userEvent }) => {
    await userEvent.click(await canvas.findByRole("textbox", { name: args.label }));
    await userEvent.keyboard("{Control>}{End}{/Control} in ");
    await openList();

    await expect(screen.getAllByRole("option")[0]).toHaveTextContent("apikey:create");
    await expect(screen.getByRole("option", { selected: true })).toHaveAccessibleDescription(
      new RegExp(m.cedarActionActions()),
    );
  },
});

// Right after the operator, the types come first and the objects by name after them.
export const SuggestingEntities = meta.story({
  args: { value: "permit (principal", minLines: 16 },
  play: async ({ args, canvas, userEvent }) => {
    await userEvent.click(await canvas.findByRole("textbox", { name: args.label }));
    await userEvent.keyboard("{Control>}{End}{/Control} in ");
    await screen.findByRole("option", { name: /Builders/ });
    await openList();

    await expect(optionTexts()).toEqual([
      "Identity",
      "Group",
      "Anonymous",
      "Build Botbuild-bot",
      "web-01Identity",
      "BuildersGroup",
      "anonymousAnonymous",
    ]);
  },
});

// A part of the username finds an identity. Its ID is only in the info beside the list.
export const FindingObjectByUsername = meta.story({
  args: { value: "permit (principal", minLines: 16 },
  play: async ({ args, canvas, userEvent }) => {
    await userEvent.click(await canvas.findByRole("textbox", { name: args.label }));
    await userEvent.keyboard("{Control>}{End}{/Control} == build-b");
    await screen.findByRole("option", { name: /Build Bot/ });
    await openList();

    const option = screen.getByRole("option", { selected: true });
    await expect(option).toHaveTextContent("Build Botbuild-bot");
    await expect(option).toHaveAccessibleDescription(new RegExp(buildBot.id));
    await userEvent.keyboard("{Tab}");
    await expect(args.onChange).toHaveBeenLastCalledWith(
      `permit (principal == Identity::"${buildBot.id}"`,
    );
  },
});

// Between the quotes, only the objects of the type. One whose name is hidden shows its ID, and the start
// of an ID finds its object.
export const SuggestingObjects = meta.story({
  args: { value: "permit (principal, action, resource == Repository::", minLines: 16 },
  play: async ({ args, canvas, userEvent }) => {
    await userEvent.click(await canvas.findByRole("textbox", { name: args.label }));
    await userEvent.keyboard('{Control>}{End}{/Control}"');
    await screen.findByRole("option", { name: /internal/ });
    await expect(optionTexts()).toEqual(["internalRepository", `${secret.id}Repository`]);

    await userEvent.keyboard(internal.id.slice(0, -1));
    await waitFor(() =>
      expect(optionTexts()).toEqual(["internalRepository", `${secret.id}Repository`]),
    );
    await userEvent.keyboard("1");
    await waitFor(() => expect(optionTexts()).toEqual(["internalRepository"]));
    await openList();
    await userEvent.keyboard("{Enter}");
    await expect(args.onChange).toHaveBeenLastCalledWith(
      `permit (principal, action, resource == Repository::"${internal.id}"`,
    );
  },
});

// Objects that load only after the list was asked for show once they're there.
export const SuggestingLateObjects = meta.story({
  args: { value: "permit (principal in Group::", minLines: 16 },
  beforeEach: ({ msw }) => {
    areGroupsReleased = false;
    msw.use(
      http.get("/api/v1/groups", async () => {
        await waitFor(() => expect(areGroupsReleased).toBe(true), { timeout: 5000 });
        return HttpResponse.json({
          data: [builders],
          pagination: { offset: 0, limit: 100, nextOffset: null },
        });
      }),
    );
  },
  play: async ({ args, canvas, userEvent }) => {
    await userEvent.click(await canvas.findByRole("textbox", { name: args.label }));
    await userEvent.keyboard('{Control>}{End}{/Control}"');
    await new Promise((resolve) => setTimeout(resolve, 300));
    await expect(screen.queryByRole("listbox")).not.toBeInTheDocument();

    areGroupsReleased = true;
    await expect(await screen.findByRole("option", { name: /Builders/ })).toBeVisible();
  },
});

// An identity that may read only groups gets the types, but no other objects.
export const SuggestingReadableObjects = meta.story({
  args: { value: "permit (principal", minLines: 16 },
  beforeEach: ({ msw }) => {
    msw.use(permissions(["group:read"]));
  },
  play: async ({ args, canvas, userEvent }) => {
    await userEvent.click(await canvas.findByRole("textbox", { name: args.label }));
    await userEvent.keyboard("{Control>}{End}{/Control} in ");
    await screen.findByRole("option", { name: /Builders/ });

    await expect(optionTexts()).toEqual([
      "Identity",
      "Group",
      "Anonymous",
      "BuildersGroup",
      "anonymousAnonymous",
    ]);
  },
});

// The distributions of the repository that the statement names.
export const SuggestingDistributions = meta.story({
  args: {
    value: `permit (principal, action == Action::"repository:pull", resource == Repository::"${internal.id}") when { context.distribution == `,
    minLines: 16,
  },
  beforeEach: ({ msw }) => {
    msw.use(
      list(`repositories/${internal.id}/distributions`, [{ name: "stable" }, { name: "testing" }]),
    );
  },
  play: async ({ args, canvas, userEvent }) => {
    await userEvent.click(await canvas.findByRole("textbox", { name: args.label }));
    await userEvent.keyboard('{Control>}{End}{/Control}"');
    await screen.findByRole("option", { name: /testing/ });
    await expect(optionTexts()).toEqual(["stable", "testing"]);

    await openList();
    await userEvent.keyboard("te{Enter}");
    await expect(args.onChange).toHaveBeenLastCalledWith(`${args.value}"testing"`);
  },
});

// Each object's name shows after its ID, but for one whose name is hidden. An ID that no list has is
// unknown.
export const Names = meta.story({
  args: { value: namingObjects },
  play: async ({ args, canvas, userEvent }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });
    await waitFor(() =>
      expect(codeEditorHintTexts(editor)).toEqual([...names, m.cedarObjectUnknown()]),
    );

    // They're no part of the source.
    await userEvent.click(editor);
    await userEvent.keyboard("{Control>}{End}{/Control}{Enter}");
    await expect(args.onChange).toHaveBeenLastCalledWith(`${namingObjects}\n`);
  },
});

export const NamesReadOnly = meta.story({
  args: { value: namingObjects, isReadOnly: true },
  play: async ({ args, canvas }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });
    await waitFor(() =>
      expect(codeEditorHintTexts(editor)).toEqual([...names, m.cedarObjectUnknown()]),
    );
  },
});

// Without the permission to list a type, its objects have no hint, not even an unknown one.
export const NamesOfReadableTypes = meta.story({
  args: { value: namingObjects, isReadOnly: true },
  beforeEach: ({ msw }) => {
    msw.use(permissions(["group:read"]));
  },
  play: async ({ args, canvas }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });
    await waitFor(() => expect(codeEditorHintTexts(editor)).toEqual(["Builders"]));
  },
});

export const NamesInGerman = meta.story({
  args: { value: `forbid (principal == Identity::"${deletedId}", action, resource);` },
  globals: { locale: "de" },
  play: async ({ args, canvas }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });
    await waitFor(() =>
      expect(codeEditorHintTexts(editor)).toEqual([m.cedarObjectUnknown({}, { locale: "de" })]),
    );
  },
});

// Resting on an action tells what it does, what it applies to and its groups.
export const HoveringAction = meta.story({
  args: {
    value:
      'permit (principal, action in [Action::"package:download", Action::"repository:pull"], resource);',
    minLines: 16,
  },
  play: async ({ args, canvas, userEvent }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });
    await userEvent.pointer(codeEditorPointer(editor, "package:download"));
    await expect(await screen.findByRole("tooltip")).toHaveTextContent(
      `${m.cedarActionGroups()}read`,
    );

    await userEvent.pointer(codeEditorPointer(editor, "repository:pull"));
    const description = describeCedarAction("repository:pull")?.map(({ text }) => text);
    await waitFor(() =>
      expect(screen.getByRole("tooltip")).toHaveTextContent(description?.join("") ?? ""),
    );
    const tooltip = screen.getByRole("tooltip");
    await expect(tooltip).toHaveTextContent(`${m.cedarActionPrincipal()}Identity, Anonymous`);
    await expect(tooltip).toHaveTextContent(`${m.cedarActionResource()}Repository`);
    await expect(tooltip).toHaveTextContent(`${m.cedarActionContext()}distribution`);
  },
});

// A large group shows only some of its actions, and how many more there are.
export const HoveringActionGroup = meta.story({
  args: { value: 'permit (principal, action in Action::"read", resource);', minLines: 16 },
  play: async ({ args, canvas, userEvent }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });
    await userEvent.pointer(codeEditorPointer(editor, '"read"'));

    const tooltip = await screen.findByRole("tooltip");
    await expect(tooltip).toHaveTextContent(m.cedarActionReadAll());
    await expect(tooltip).toHaveTextContent(/apikey:read, .* \d+ /);
    await expect(tooltip.clientHeight).toBeLessThan(300);
  },
});

// The name after an ID belongs to the object: resting on it tells the username too.
export const HoveringName = meta.story({
  args: { value: namingObjects, isReadOnly: true },
  play: async ({ args, canvas, userEvent }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });
    await waitFor(() => expect(codeEditorHintTexts(editor)).toContain("Build Bot"));
    await userEvent.pointer(codeEditorPointer(editor, "Build Bot"));

    const tooltip = await screen.findByRole("tooltip");
    await expect(tooltip).toHaveTextContent(`${m.cedarObjectType()}Identity`);
    await expect(tooltip).toHaveTextContent(`${m.cedarObjectName()}Build Bot`);
    await expect(tooltip).toHaveTextContent(`${m.username()}build-bot`);
  },
});

export const HoveringObject = meta.story({
  args: { value: namingObjects, isReadOnly: true },
  play: async ({ args, canvas, userEvent }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });
    await waitFor(() => expect(codeEditorHintTexts(editor)).toContain("internal"));
    await userEvent.pointer(codeEditorPointer(editor, internal.id));

    const tooltip = await screen.findByRole("tooltip");
    await expect(tooltip).toHaveTextContent(`${m.cedarObjectType()}Repository`);
    await expect(tooltip).toHaveTextContent(`${m.cedarObjectName()}internal`);
  },
});

// The editor can't tell whether an unknown object is missing or hidden.
export const HoveringUnknownObject = meta.story({
  args: { value: namingObjects, isReadOnly: true },
  play: async ({ args, canvas, userEvent }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });
    await waitFor(() => expect(codeEditorHintTexts(editor)).toContain(m.cedarObjectUnknown()));
    await userEvent.pointer(codeEditorPointer(editor, deletedId));

    await expect(await screen.findByRole("tooltip")).toHaveTextContent(m.cedarObjectUnknownInfo());
  },
});

// What the server rejects is an error, and what it saves without it ever matching, or what the editor can't
// confirm, a warning. F8 shows the message of the first one.
export const Problems = meta.story({
  args: {
    value: `permit (principal, action == Action::"read", resource);

forbid (principal, action == Action::"repository:pull", resource == Repository::"${internal.id}")
when { context.distribution == "stabel" && principal != Identity::"${deletedId}" };`,
    minLines: 16,
  },
  beforeEach: ({ msw }) => {
    msw.use(list(`repositories/${internal.id}/distributions`, [{ name: "stable" }]));
  },
  play: async ({ args, canvas, userEvent }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });
    await waitFor(
      async () => {
        await expect(codeEditorProblemTexts(editor, "error").join("")).toBe(
          'action == Action::"read"',
        );
        await expect(codeEditorProblemTexts(editor, "warning")).toEqual([
          '"stabel"',
          `"${deletedId}"`,
        ]);
      },
      { timeout: 4000 },
    );

    await userEvent.click(editor);
    await userEvent.keyboard("{Control>}{Home}{/Control}{F8}");
    await expect(await screen.findByText(m.cedarCheckGroupInScope({ id: "read" }))).toBeVisible();
  },
});

// The warning about an unknown object takes the place of what the tooltip tells about it otherwise.
export const HoveringWarning = meta.story({
  args: {
    value: `permit (principal == Identity::"${deletedId}", action, resource);`,
    minLines: 16,
  },
  play: async ({ args, canvas, userEvent }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });
    await waitFor(
      () => expect(codeEditorProblemTexts(editor, "warning")).toEqual([`"${deletedId}"`]),
      { timeout: 4000 },
    );
    await userEvent.pointer(codeEditorPointer(editor, deletedId));

    await expect(await screen.findByText(m.cedarObjectUnknownInfo())).toBeVisible();
    await expect(screen.getByText(m.codeEditorWarning())).toBeVisible();
  },
});

// Without the permission to list a type, nothing is said about its objects.
export const NoProblemsOfHiddenTypes = meta.story({
  args: { value: `forbid (principal == Identity::"${deletedId}", action, resource is Repo);` },
  beforeEach: ({ msw }) => {
    msw.use(permissions(["group:read"]));
  },
  play: async ({ args, canvas }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });
    await waitFor(() => expect(codeEditorProblemTexts(editor, "error")).toEqual(["Repo"]), {
      timeout: 4000,
    });
    await expect(codeEditorProblemTexts(editor, "warning")).toEqual([]);
  },
});
