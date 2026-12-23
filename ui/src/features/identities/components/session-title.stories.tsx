import { expect } from "storybook/test";

import preview from "#.storybook/preview";
import { SessionTitle } from "@/features/identities/components/session-title.tsx";
import { m } from "@/paraglide/messages.js";

const text = { name: "curl/8.17.0", long: "Mozilla/5.0 (X11; Linux x86_64) ".repeat(4) };

const meta = preview.meta({
  component: SessionTitle,
  args: { name: text.name, isCurrent: false },
});

// Another session's user agent.
export const Default = meta.story({
  play: async ({ canvas }) => {
    await expect(canvas.getByText(text.name)).toBeVisible();
    await expect(canvas.queryByText(m.sessionCurrent())).not.toBeInTheDocument();
  },
});

// A long user agent of the current session ends in an ellipsis and keeps the badge in view.
export const Current = meta.story({
  args: { name: text.long, isCurrent: true },
  decorators: [
    (Story) => (
      <div style={{ inlineSize: "16rem", overflow: "hidden" }}>
        <Story />
      </div>
    ),
  ],
  play: async ({ canvas }) => {
    await expect(canvas.getByText(m.sessionCurrent())).toBeVisible();
    const name = canvas.getByText(text.long.trim(), { normalizer: (s) => s.trim() });
    await expect(name.scrollWidth).toBeGreaterThan(name.clientWidth);
  },
});
