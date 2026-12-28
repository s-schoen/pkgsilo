import { describe, expect, it, vi } from "vitest";

import { onDemand } from "@/lib/on-demand.ts";

describe("onDemand", () => {
  it("loads the module once, for calls during the load and after it", async () => {
    const importModule = vi.fn<() => Promise<string>>().mockResolvedValue("module");
    const module = onDemand(importModule);
    expect(importModule).not.toHaveBeenCalled();
    expect(module.loaded()).toBeUndefined();

    await expect(Promise.all([module.load(), module.load()])).resolves.toEqual([
      "module",
      "module",
    ]);
    await module.load();

    expect(module.loaded()).toBe("module");
    expect(importModule).toHaveBeenCalledOnce();
  });

  it("loads again after a failed load", async () => {
    const failure = new Error("The file is gone.");
    const importModule = vi
      .fn<() => Promise<string>>()
      .mockRejectedValueOnce(failure)
      .mockResolvedValue("module");
    const module = onDemand(importModule);

    await expect(module.load()).rejects.toBe(failure);
    expect(module.loaded()).toBeUndefined();

    await expect(module.load()).resolves.toBe("module");
    expect(importModule).toHaveBeenCalledTimes(2);
  });
});
