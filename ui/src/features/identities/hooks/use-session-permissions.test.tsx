import { waitFor } from "@testing-library/react";
import { http } from "msw";
import { describe, expect, it } from "vitest";

import { useSessionPermissions } from "@/features/identities/hooks/use-session-permissions.ts";
import { renderHookWithClient } from "@/test/render.tsx";
import { server } from "@/test/server.ts";
import { permissions, signedIn, unauthorized } from "@/test/session.ts";

import type { SessionResponse } from "@/api/gen/client/model/sessionResponse.ts";
import type { Action } from "@/features/permissions/types/action.ts";

// The id of the session that signedIn() is signed in with.
const currentId = "00000000-0000-4000-8000-000000000001";

const other: SessionResponse = {
  id: "00000000-0000-4000-8000-0000000000d1",
  allowedActions: ["session:delete"],
};

// Renders the hook once the permissions have loaded.
async function render(allowedActions: ReadonlyArray<Action>) {
  server.use(permissions(allowedActions));
  const { result } = renderHookWithClient(() => useSessionPermissions());
  await waitFor(() => {
    expect(result.current).not.toBeNull();
  });
  return result;
}

describe("useSessionPermissions", () => {
  it("may read sessions with session:read only", async () => {
    server.use(...signedIn());

    expect((await render(["session:read"])).current.canRead).toBe(true);
    expect((await render(["identity:read", "apikey:read"])).current.canRead).toBe(false);
  });

  it("ends a session that allows session:delete, and none without allowedActions", async () => {
    server.use(...signedIn());
    const result = await render(["session:read"]);

    await waitFor(() => {
      expect(result.current.of(other)).toEqual({ canEnd: true });
    });
    expect(result.current.of({ ...other, allowedActions: [] })).toEqual({ canEnd: false });
    expect(result.current.of({ id: other.id })).toEqual({ canEnd: false });
  });

  it("never ends the current session", async () => {
    server.use(...signedIn());
    const result = await render(["session:read"]);

    await waitFor(() => {
      expect(result.current.of(other).canEnd).toBe(true);
    });
    expect(result.current.of({ ...other, id: currentId })).toEqual({ canEnd: false });
  });

  it("ends no session while it doesn't know the current one", async () => {
    server.use(...signedIn());
    server.use(http.get("/api/v1/sessions/current", unauthorized));
    const result = await render(["session:read"]);

    expect(result.current.of(other)).toEqual({ canEnd: false });
  });
});
