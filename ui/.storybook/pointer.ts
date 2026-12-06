import type { BrowserCommand } from "vitest/node";

// Moves Chromium's own pointer off the page, which vitest.setup.ts does before the stories of a file.
// The stories' userEvent dispatches its events itself, so the browser's pointer rests where it
// started, at the top left corner, where every story renders. Whenever the layout changes under it,
// Chromium sends that pointer's pointerover to the element below, and React Aria ends a hover that a
// story's userEvent began on another element. Off the page, the pointer is over no element.
export const movePointerOffPage: BrowserCommand<[]> = async (context) => {
  if (context.provider.name !== "playwright") {
    throw new Error(`movePointerOffPage supports Playwright only, not ${context.provider.name}`);
  }
  await context.page.mouse.move(-1, -1);
};

declare module "vitest/browser" {
  interface BrowserCommands {
    movePointerOffPage: () => Promise<void>;
  }
}
