import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it } from "vitest";

import { useCedarDistributions } from "@/features/policies/hooks/use-cedar-distributions.ts";
import { renderHookWithClient } from "@/test/render.tsx";
import { server } from "@/test/server.ts";
import { permissions, signedIn } from "@/test/session.ts";

import type { LoadCedarDistributions } from "@/features/policies/components/cedar-objects-data.ts";

const readable = "00000000-0000-4000-8000-000000000401";
const unreadable = "00000000-0000-4000-8000-000000000402";
const failing = "00000000-0000-4000-8000-000000000403";
const allowedActions = ["repository:readDistributions"];

// The requests, as their paths.
let requested: Array<string> = [];

function page(data: Array<object>) {
  return HttpResponse.json({ data, pagination: { offset: 0, limit: 100, nextOffset: null } });
}

function handlers() {
  return [
    http.get("/api/v1/repositories", () => {
      requested.push("repositories");
      return page([
        { id: readable, allowedActions },
        { id: unreadable, allowedActions: [] },
        { id: failing, allowedActions },
      ]);
    }),
    http.get("/api/v1/repositories/:id/distributions", ({ params }) => {
      requested.push(String(params["id"]));
      return params["id"] === failing
        ? HttpResponse.json(
            { type: "about:blank", title: "Internal Server Error", status: 500 },
            { status: 500, headers: { "Content-Type": "application/problem+json" } },
          )
        : page([{ name: "stable" }, { name: "testing" }]);
    }),
  ];
}

// The hook's function, once the permissions have loaded.
async function renderLoad(): Promise<LoadCedarDistributions> {
  const { result } = renderHookWithClient(() => useCedarDistributions());
  await expect.poll(() => result.current).toBeTypeOf("function");
  return result.current;
}

describe("useCedarDistributions", () => {
  beforeEach(() => {
    requested = [];
    server.use(...signedIn(), ...handlers());
  });

  it("loads the distributions of a repository once", async () => {
    const load = await renderLoad();

    expect(await load(readable)).toEqual(["stable", "testing"]);
    expect(await load(readable)).toEqual(["stable", "testing"]);
    expect(requested).toEqual(["repositories", readable]);
  });

  it.each([
    ["whose distributions the identity may not read", unreadable],
    ["that isn't there", "nope"],
  ])("requests none of a repository %s", async (_name, id) => {
    const load = await renderLoad();

    expect(await load(id)).toBeUndefined();
    expect(requested).toEqual(["repositories"]);
  });

  it("requests nothing of an identity that may not list the repositories", async () => {
    server.use(permissions(["group:read"]));
    const load = await renderLoad();

    expect(await load(readable)).toBeUndefined();
    expect(requested).toEqual([]);
  });

  it("gives nothing if they fail to load", async () => {
    const load = await renderLoad();

    expect(await load(failing)).toBeUndefined();
  });
});
