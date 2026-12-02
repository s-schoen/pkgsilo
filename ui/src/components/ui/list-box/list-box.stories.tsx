import IconUsers from "@tabler/icons-react/icons/IconUsers";
import { expect, fn } from "storybook/test";

import preview from "#.storybook/preview";
import { ListBox, ListBoxItem } from "@/components/ui/list-box";
import { m } from "@/paraglide/messages.js";
import { initials } from "@/utils/initials.ts";

import type { ComponentProps } from "react";

const groups = [
  { id: "admins", name: "Administrators", members: "2 members" },
  { id: "maintainers", name: "Maintainers", members: "5 members" },
  { id: "readers", name: "Readers", members: "12 members" },
];

type Group = (typeof groups)[number];

// The ListBox of the groups: ListBox is generic over its items, which the stories fix.
function GroupListBox(props: Omit<ComponentProps<typeof ListBox<Group>>, "children">) {
  return (
    <ListBox {...props}>{(group) => <ListBoxItem id={group.id}>{group.name}</ListBoxItem>}</ListBox>
  );
}

const meta = preview.meta({
  component: GroupListBox,
  args: {
    "aria-label": "Groups",
    items: groups,
    selectionMode: "single",
    onSelectionChange: fn(),
  },
});

// A click selects an option, which shows its check.
export const Default = meta.story({
  play: async ({ args, canvas, userEvent }) => {
    const option = canvas.getByRole("option", { name: "Maintainers" });

    await userEvent.click(option);

    await expect(option).toHaveAttribute("aria-selected", "true");
    await expect(args.onSelectionChange).toHaveBeenCalledOnce();
  },
});

// The arrow keys move between the options, and Enter selects one.
export const SelectedWithKeyboard = meta.story({
  play: async ({ canvas, userEvent }) => {
    await userEvent.tab();
    await userEvent.keyboard("{ArrowDown}{Enter}");

    await expect(canvas.getByRole("option", { name: "Maintainers" })).toHaveAttribute(
      "aria-selected",
      "true",
    );
  },
});

// An option that can't be picked.
export const DisabledOption = meta.story({
  args: { disabledKeys: ["admins"] },
  play: async ({ canvas }) => {
    await expect(canvas.getByRole("option", { name: "Administrators" })).toHaveAttribute(
      "aria-disabled",
      "true",
    );
  },
});

// A list without options says so.
export const Empty = meta.story({
  args: { items: [] },
  play: async ({ canvas }) => {
    await expect(canvas.getByText(m.noResults())).toBeVisible();
  },
});

// The options of the groups with a leading icon and their member counts as descriptions.
function DescribedGroupListBox(props: Omit<ComponentProps<typeof ListBox<Group>>, "children">) {
  return (
    <ListBox {...props}>
      {(group) => (
        <ListBoxItem
          id={group.id}
          description={group.members}
          leading={<IconUsers aria-hidden width="1.2em" height="1.2em" />}
        >
          {group.name}
        </ListBoxItem>
      )}
    </ListBox>
  );
}

// The options of the groups with their initials before the names, as an avatar shows them.
function InitialsGroupListBox(props: Omit<ComponentProps<typeof ListBox<Group>>, "children">) {
  return (
    <ListBox {...props}>
      {(group) => (
        <ListBoxItem id={group.id} leading={<span>{initials(group.name)}</span>}>
          {group.name}
        </ListBoxItem>
      )}
    </ListBox>
  );
}

// A leading element is decorative, hidden from screen readers even with text, such as an avatar's
// initials: the option's name is its text alone.
export const WithLeading = meta.story({
  render: (args) => <InitialsGroupListBox {...args} />,
  play: async ({ canvas }) => {
    await expect(canvas.getByText("M")).toBeVisible();
    await expect(canvas.getByRole("option", { name: "Maintainers" })).toBeVisible();
  },
});

// An option with a leading element and a description below its text, which both name it; the
// leading icon is decorative.
export const WithDescription = meta.story({
  render: (args) => <DescribedGroupListBox {...args} />,
  play: async ({ args, canvas, userEvent }) => {
    const option = canvas.getByRole("option", { name: "Maintainers 5 members" });
    await expect(canvas.getByText("12 members")).toBeVisible();

    await userEvent.click(option);

    await expect(option).toHaveAttribute("aria-selected", "true");
    await expect(args.onSelectionChange).toHaveBeenCalledOnce();
  },
});
