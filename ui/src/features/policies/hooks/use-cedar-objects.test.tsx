import { useDbClient } from "@tanstack/react-db";
import { act, waitFor } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it } from "vitest";

import { getPatchGroupMockHandler } from "@/api/gen/client/groups/groups.msw.ts";
import { groupsCollection } from "@/features/groups/api/groups-collection.ts";
import { useCedarObjects } from "@/features/policies/hooks/use-cedar-objects.ts";
import { renderHookWithClient } from "@/test/render.tsx";
import { server } from "@/test/server.ts";
import { permissions, signedIn } from "@/test/session.ts";

const id = "00000000-0000-4000-8000-000000000001";
const listActions = [
  "identity:read",
  "group:read",
  "repository:read",
  "signingkey:read",
  "policy:read",
];

// The lists that were requested, as their paths.
let requested: Array<string> = [];

// Answers every list with one object, whose names all have the list's path.
function lists() {
  return http.get("/api/v1/:list", ({ params }) => {
    const path = String(params["list"]);
    requested.push(path);
    const row = path === "identities" ? { id, username: path } : { id, name: path };
    return HttpResponse.json({
      data: [row],
      pagination: { offset: 0, limit: 100, nextOffset: null },
    });
  });
}

describe("useCedarObjects", () => {
  beforeEach(() => {
    requested = [];
    server.use(lists(), ...signedIn());
  });

  it("loads the list of every type", async () => {
    server.use(permissions(listActions));
    const { result } = renderHookWithClient(() => useCedarObjects("all"));

    await waitFor(() => {
      expect(result.current.size).toBe(5);
    });
    expect(result.current.get("Identity")?.get(id)).toEqual({ id, username: "identities" });
    expect(result.current.get("Group")?.get(id)).toEqual({ id, name: "groups" });
    expect(result.current.get("Repository")?.get(id)).toEqual({ id, name: "repositories" });
    expect(result.current.get("SigningKey")?.get(id)).toEqual({ id, name: "signing-keys" });
    expect(result.current.get("Policy")?.get(id)).toEqual({ id, name: "policies" });
  });

  it("requests only the lists of the given types, and none that the identity may not read", async () => {
    server.use(permissions(listActions.filter((action) => action !== "repository:read")));
    const types = new Set(["Group", "Repository", "Action"]);
    const { result } = renderHookWithClient(() => useCedarObjects(types));

    await waitFor(() => {
      expect(result.current.size).toBe(1);
    });
    expect([...result.current.keys()]).toEqual(["Group"]);
    expect(requested).toEqual(["groups"]);
  });

  it("leaves out a list that failed to load", async () => {
    let hasFailed = false;
    server.use(
      http.get("/api/v1/groups", () => {
        hasFailed = true;
        return HttpResponse.json(
          { type: "about:blank", title: "Internal Server Error", status: 500 },
          { status: 500, headers: { "Content-Type": "application/problem+json" } },
        );
      }),
    );
    const types = new Set(["Group", "Repository"]);
    const { result } = renderHookWithClient(() => useCedarObjects(types));

    await waitFor(() => {
      expect(result.current.has("Repository")).toBe(true);
      expect(hasFailed).toBe(true);
    });
    // The failure takes a moment to reach the hook.
    await act(async () => new Promise((resolve) => setTimeout(resolve, 50)));
    expect(result.current.has("Group")).toBe(false);
  });

  it("follows a rename", async () => {
    server.use(getPatchGroupMockHandler({ data: { id, name: "renamed" } }));
    const types = new Set(["Group"]);
    const { result } = renderHookWithClient(() => ({
      objects: useCedarObjects(types),
      client: useDbClient(),
    }));
    await waitFor(() => {
      expect(result.current.objects.get("Group")?.get(id)?.name).toBe("groups");
    });

    act(() => {
      result.current.client.collection(groupsCollection).update(id, (group) => {
        group.name = "renamed";
      });
    });

    await waitFor(() => {
      expect(result.current.objects.get("Group")?.get(id)?.name).toBe("renamed");
    });
  });
});
