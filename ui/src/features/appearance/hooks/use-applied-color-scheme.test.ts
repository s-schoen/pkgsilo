import { act, renderHook, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";

import { useAppliedColorScheme } from "@/features/appearance/hooks/use-applied-color-scheme.ts";
import { applyColorScheme } from "@/features/appearance/utils/color-scheme.ts";

afterEach(() => {
  applyColorScheme("system");
});

describe("useAppliedColorScheme", () => {
  it("is undefined while the page follows the system", () => {
    const { result } = renderHook(() => useAppliedColorScheme());

    expect(result.current).toBeUndefined();
  });

  it("follows the scheme that the page applies", async () => {
    const { result } = renderHook(() => useAppliedColorScheme());

    act(() => {
      applyColorScheme("franzi");
    });
    await waitFor(() => {
      expect(result.current).toBe("franzi");
    });

    act(() => {
      applyColorScheme("system");
    });
    await waitFor(() => {
      expect(result.current).toBeUndefined();
    });
  });
});
