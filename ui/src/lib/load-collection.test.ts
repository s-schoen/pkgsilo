import { describe, expect, it, vi } from "vitest";

import { loadCollection } from "@/lib/load-collection.ts";

function collection(status: string) {
  return {
    status,
    preload: vi.fn<() => Promise<void>>().mockResolvedValue(),
    reload: vi.fn<() => Promise<void>>().mockResolvedValue(),
  };
}

describe("loadCollection", () => {
  it.each(["idle", "loading", "ready", "cleaned-up"])(
    "preloads a collection that is %s",
    async (status) => {
      const target = collection(status);

      await loadCollection(target);

      expect(target.preload).toHaveBeenCalledOnce();
      expect(target.reload).not.toHaveBeenCalled();
    },
  );

  it("loads a collection again that failed to load", async () => {
    const target = collection("error");

    await loadCollection(target);

    expect(target.reload).toHaveBeenCalledOnce();
    expect(target.preload).not.toHaveBeenCalled();
  });

  it("rejects when the load fails", async () => {
    const target = collection("error");
    target.reload.mockRejectedValue(new Error("The API failed."));

    await expect(loadCollection(target)).rejects.toThrow("The API failed.");
  });
});
