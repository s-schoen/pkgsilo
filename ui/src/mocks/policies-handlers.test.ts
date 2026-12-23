import { beforeEach, describe, expect, it } from "vitest";

import {
  createPolicy,
  deletePolicy,
  getPolicy,
  listPolicies,
  patchPolicy,
  replacePolicy,
} from "@/api/gen/client/policies/policies.ts";
import { adminId, readerId, selfId } from "@/mocks/identities-data.ts";
import { fixedPolicies } from "@/mocks/policies-data.ts";
import { createPoliciesHandlers } from "@/mocks/policies-handlers.ts";
import { createPoliciesStore } from "@/mocks/policies-store.ts";
import { errorOf } from "@/test/api-error.ts";
import { server } from "@/test/server.ts";

import type { PolicyResponse } from "@/api/gen/client/model/policyResponse.ts";
import type { Actor } from "@/mocks/personas.ts";

const admin: Actor = { id: adminId, persona: "admin" };
const reader: Actor = { id: readerId, persona: "reader" };
const self: Actor = { id: selfId, persona: "self" };

const unknownId = "00000000-0000-4000-8000-0000000000ff";
// The fixed policy with this name.
function fixedPolicy(name: string): PolicyResponse {
  const policy = fixedPolicies.find((candidate) => candidate.name === name);
  if (policy === undefined) {
    throw new Error(`no fixed policy has the name ${name}`);
  }
  return policy;
}

const administrators = fixedPolicy("administrators");
const readOwnIdentity = fixedPolicy("read-own-identity");

const permitAll = "permit (principal, action, resource);";

// Serves the fixed policies to actor.
function serveAs(actor: Actor) {
  server.use(
    ...createPoliciesHandlers(createPoliciesStore({ actorId: () => actor.id }), () => actor),
  );
}

const everyPolicyAction = ["policy:delete", "policy:update:name", "policy:update:source"];

// The handlers over a store of the fixed policies, through the generated client, as the UI calls
// them.
describe("createPoliciesHandlers", () => {
  beforeEach(() => {
    serveAs(admin);
  });

  it("lists a page in the collection envelope, with the actions that the admin may do", async () => {
    const response = await listPolicies({ offset: 0, limit: 3 });

    expect(response.status).toBe(200);
    expect(response.data.data).toEqual(
      fixedPolicies.slice(0, 3).map((policy) => ({ ...policy, allowedActions: everyPolicyAction })),
    );
    expect(response.data.pagination).toEqual({ offset: 0, limit: 3, nextOffset: 3 });
  });

  it("finds a policy by its exact name", async () => {
    const found = await listPolicies({ name: "read-own-identity" });

    expect(found.data.data.map(({ id }) => id)).toEqual([readOwnIdentity.id]);
    expect((await listPolicies({ name: "read-own" })).data.data).toEqual([]);
    expect((await listPolicies({ name: "" })).data.data).toEqual([]);
  });

  it("creates a policy with its Location, which later requests find", async () => {
    const created = await createPolicy({ name: "qa", source: permitAll });

    expect(created.status).toBe(201);
    const { id } = created.data.data;
    expect(created.headers.get("Location")).toBe(`/api/v1/policies/${id}`);
    expect((await getPolicy(id)).data.data).toMatchObject({
      name: "qa",
      source: permitAll,
      createdBy: adminId,
      allowedActions: everyPolicyAction,
    });
  });

  it("answers a taken name with 409, an invalid source with invalid-policy", async () => {
    expect(
      await errorOf(createPolicy({ name: administrators.name ?? "", source: permitAll })),
    ).toMatchObject({ status: 409, info: { type: "https://pkgsilo/problems/policy-name-taken" } });
    expect(
      await errorOf(patchPolicy(readOwnIdentity.id, { source: "allow everything" })),
    ).toMatchObject({
      status: 422,
      info: {
        type: "https://pkgsilo/problems/invalid-policy",
        detail: expect.stringMatching(/^The policy is invalid: /) as string,
      },
    });
    expect(await errorOf(createPolicy({ name: " ", source: permitAll }))).toMatchObject({
      status: 422,
      info: { type: "https://pkgsilo/problems/invalid-body", errors: [{ pointer: "#/name" }] },
    });
  });

  it("patches and replaces a policy", async () => {
    const patched = await patchPolicy(readOwnIdentity.id, { source: permitAll });
    const replaced = await replacePolicy(readOwnIdentity.id, {
      name: "everything",
      source: permitAll,
    });

    expect(patched.data.data).toMatchObject({
      name: readOwnIdentity.name,
      source: permitAll,
      updatedBy: adminId,
    });
    expect(replaced.data.data.name).toBe("everything");
    expect((await getPolicy(readOwnIdentity.id)).data.data.name).toBe("everything");
  });

  it("answers a missing policy with 404", async () => {
    for (const request of [
      getPolicy(unknownId),
      getPolicy("not-a-uuid"),
      patchPolicy(unknownId, { name: "x" }),
      replacePolicy(unknownId, { name: "x", source: permitAll }),
      deletePolicy(unknownId),
    ]) {
      expect(await errorOf(request)).toMatchObject({
        status: 404,
        info: { type: "https://pkgsilo/problems/policy-not-found" },
      });
    }
  });

  it("deletes a policy", async () => {
    expect((await deletePolicy(administrators.id)).status).toBe(204);

    expect((await errorOf(getPolicy(administrators.id))).status).toBe(404);
    expect((await listPolicies()).data.data.map(({ id }) => id)).not.toContain(administrators.id);
  });
});

describe("createPoliciesHandlers for the reader and self", () => {
  it.each([reader, self])("allows only reading, to $persona", async (actor) => {
    serveAs(actor);

    const response = await listPolicies({ offset: 0, limit: 100 });

    expect(response.data.data.map(({ source }) => source)).toEqual(
      fixedPolicies.map(({ source }) => source),
    );
    expect(response.data.data.map(({ allowedActions }) => allowedActions)).toEqual(
      fixedPolicies.map(() => []),
    );
  });

  it("denies every write", async () => {
    serveAs(reader);

    expect(await errorOf(createPolicy({ name: "qa", source: permitAll }))).toMatchObject({
      status: 403,
      info: {
        type: "https://pkgsilo/problems/fields-denied",
        errors: [{ pointer: "#/name" }, { pointer: "#/source" }],
      },
    });
    expect(await errorOf(patchPolicy(administrators.id, { source: permitAll }))).toMatchObject({
      status: 403,
      info: { type: "https://pkgsilo/problems/fields-denied", errors: [{ pointer: "#/source" }] },
    });
    expect((await patchPolicy(administrators.id, {})).data.data.name).toBe(administrators.name);
    expect(await errorOf(deletePolicy(administrators.id))).toMatchObject({
      status: 403,
      info: { type: "about:blank" },
    });
    expect((await getPolicy(administrators.id)).data.data).toMatchObject({
      name: administrators.name,
      source: administrators.source,
    });
  });
});
