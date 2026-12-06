import { beforeAll } from "vitest";
import { commands } from "vitest/browser";

// The stories' tests run this in the browser before each file of stories (vitest.config.ts), and
// Storybook never loads it. The command runs in Vitest's process: pointer.ts.
beforeAll(async () => {
  await commands.movePointerOffPage();
});
