import IconCheck from "@tabler/icons-react/icons/IconCheck";
import { expect } from "storybook/test";

import preview from "#.storybook/preview";
import { Badge } from "@/components/ui/badge";

const meta = preview.meta({
  component: Badge,
  args: { children: "Member" },
  // An icon is a component, which the controls can't edit.
  argTypes: { icon: { control: false } },
});

// A plain label.
export const Neutral = meta.story({
  play: async ({ args, canvas }) => {
    await expect(canvas.getByText(args.children)).toBeVisible();
  },
});

// What's selected or new.
export const Accent = meta.story({
  args: { variant: "accent", children: "New" },
});

// What works, such as an active key.
export const Success = meta.story({
  args: { variant: "success", children: "Active" },
});

// What needs attention, such as a key that expires soon.
export const Warning = meta.story({
  args: { variant: "warning", children: "Expires soon" },
});

// What failed or ended, such as an expired key.
export const Danger = meta.story({
  args: { variant: "danger", children: "Expired" },
});

// A property of a row in a data table, such as the key's owner.
export const Property = meta.story({
  args: { variant: "property", children: "ci-bot" },
});

// A property's value is data of any length: the chip stays within its parent and cuts it short.
export const LongProperty = meta.story({
  args: { variant: "property", children: "a-username-without-spaces-".repeat(4), icon: IconCheck },
  render: (args) => (
    <div style={{ display: "flex", inlineSize: "12rem" }}>
      <Badge {...args} />
    </div>
  ),
  play: async ({ args, canvas }) => {
    const value = canvas.getByText(args.children);
    const chip = value.parentElement;
    await expect(chip?.getBoundingClientRect().width).toBeLessThanOrEqual(
      chip?.parentElement?.getBoundingClientRect().width ?? 0,
    );
    await expect(value.scrollWidth).toBeGreaterThan(value.clientWidth);
  },
});

// The icon is decorative: the text alone names the status.
export const WithIcon = meta.story({
  args: { variant: "success", children: "Active", icon: IconCheck },
  play: async ({ args, canvas, canvasElement }) => {
    await expect(canvas.getByText(args.children)).toBeVisible();
    await expect(canvasElement.querySelector("svg")).toHaveAttribute("aria-hidden", "true");
  },
});
