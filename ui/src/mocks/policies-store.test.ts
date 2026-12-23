import { describe, expect, it } from "vitest";

import { pkgsiloId } from "@/mocks/identities-data.ts";
import { fixedPolicies } from "@/mocks/policies-data.ts";
import { createPoliciesStore, maxSourceBytes } from "@/mocks/policies-store.ts";

import type { PolicyResponse } from "@/api/gen/client/model/policyResponse.ts";
import type { StoreResult } from "@/mocks/problems.ts";

const actorId = "00000000-0000-4000-8000-0000000000aa";
const newId = "00000000-0000-4000-8000-0000000000bb";
const unknownId = "00000000-0000-4000-8000-0000000000ff";
const at = new Date("2026-12-02T12:00:00Z");
const page = { offset: 0, limit: 10 };

const permitAll = "permit (principal, action, resource);";

const ops: PolicyResponse = {
  id: "00000000-0000-4000-8000-000000000001",
  name: "ops",
  source: permitAll,
  createdBy: pkgsiloId,
  updatedBy: pkgsiloId,
  createdAt: "2026-01-01T00:00:00Z",
  updatedAt: "2026-01-01T00:00:00Z",
};
const dev: PolicyResponse = {
  ...ops,
  id: "00000000-0000-4000-8000-000000000002",
  name: "dev",
  source: 'forbid (principal, action == Action::"identity:delete", resource);',
};

function storeOf(policies: Array<PolicyResponse> = [ops, dev]) {
  return createPoliciesStore({
    policies,
    actorId: () => actorId,
    now: () => at,
    newId: () => newId,
  });
}

// The value of a result that must have succeeded.
function valueOf<T>(result: StoreResult<T>): T {
  if (!result.ok) {
    throw new Error(`expected success, got ${result.problem.type}`);
  }
  return result.value;
}

// The problem of a result that must have failed.
function problemOf<T>(result: StoreResult<T>) {
  if (result.ok) {
    throw new Error("expected a problem");
  }
  return result.problem;
}

const invalidPolicy = "https://pkgsilo/problems/invalid-policy";
const invalidBody = "https://pkgsilo/problems/invalid-body";

describe("createPoliciesStore", () => {
  it("starts with the fixed policies", () => {
    const store = createPoliciesStore({ actorId: () => actorId });

    expect(store.list({ offset: 0, limit: 100 }).data).toEqual(fixedPolicies);
  });

  it("lists a page in the order of creation, with only the visible ones and the name", () => {
    const store = storeOf();

    expect(store.list({ offset: 1, limit: 1 })).toEqual({
      data: [dev],
      pagination: { offset: 1, limit: 1, nextOffset: null },
    });
    expect(store.list(page, ({ id }) => id === dev.id).data).toEqual([dev]);
    expect(store.list(page, undefined, ops.name).data).toEqual([ops]);
    expect(store.list(page, ({ id }) => id === dev.id, ops.name).data).toEqual([]);
    expect(store.list(page, undefined, "missing").data).toEqual([]);
  });

  it("gets a policy, and answers a missing one with policy-not-found", () => {
    const store = storeOf();

    expect(valueOf(store.get(ops.id))).toEqual(ops);
    expect(problemOf(store.get(unknownId))).toMatchObject({
      status: 404,
      type: "https://pkgsilo/problems/policy-not-found",
    });
  });

  it("creates a policy as the actor, at now", () => {
    const store = storeOf();

    const created = valueOf(store.create({ name: "qa", source: permitAll }));

    expect(created).toEqual({
      id: newId,
      name: "qa",
      source: permitAll,
      createdBy: actorId,
      updatedBy: actorId,
      createdAt: at.toISOString(),
      updatedAt: at.toISOString(),
    });
    expect(store.list(page).data.map(({ id }) => id)).toEqual([ops.id, dev.id, newId]);
  });

  it("checks the body's fields", () => {
    const store = storeOf();

    expect(problemOf(store.create({}))).toMatchObject({
      status: 422,
      type: invalidBody,
      errors: [
        { pointer: "#/name", detail: "cannot be blank" },
        { pointer: "#/source", detail: "cannot be blank" },
      ],
    });
    expect(problemOf(store.create({ name: " ", source: permitAll }))).toMatchObject({
      type: invalidBody,
      errors: [{ pointer: "#/name", detail: "must not be blank" }],
    });
    expect(problemOf(store.patch(ops.id, { source: null }))).toMatchObject({
      type: invalidBody,
      errors: [{ pointer: "#/source" }],
    });
    expect(problemOf(store.create({ name: 1, source: permitAll }))).toMatchObject({ status: 400 });
    expect(store.check({}, true)).toBeUndefined();
  });

  it("answers a source without a statement, or too large, with invalid-policy", () => {
    const store = storeOf();

    const empty = problemOf(store.create({ name: "qa", source: "// nothing" }));
    expect(empty).toMatchObject({ status: 422, type: invalidPolicy });
    expect(empty.detail).toMatch(/^The policy is invalid: /);
    expect(
      problemOf(store.patch(ops.id, { source: `${permitAll}${" ".repeat(maxSourceBytes)}` })),
    ).toMatchObject({
      type: invalidPolicy,
      detail: expect.stringContaining("16384 bytes") as string,
    });
    // Bytes, not characters: 6000 three-byte characters are more than 16 KiB.
    expect(
      problemOf(store.patch(ops.id, { source: `${permitAll}${"€".repeat(6000)}` })),
    ).toMatchObject({
      type: invalidPolicy,
    });
    expect(valueOf(store.get(ops.id))).toEqual(ops);
  });

  it("answers a taken name with policy-name-taken, after the source", () => {
    const store = storeOf();

    expect(problemOf(store.create({ name: "dev", source: permitAll }))).toMatchObject({
      status: 409,
      type: "https://pkgsilo/problems/policy-name-taken",
    });
    expect(problemOf(store.patch(ops.id, { name: "dev" }))).toMatchObject({ status: 409 });
    expect(problemOf(store.create({ name: "dev", source: "nope" }))).toMatchObject({
      type: invalidPolicy,
    });
    expect(valueOf(store.patch(ops.id, { name: "ops" })).name).toBe("ops");
  });

  it("patches only the fields in the patch, and nothing without any", () => {
    const store = storeOf();

    expect(valueOf(store.patch(ops.id, {}))).toEqual(ops);
    const renamed = valueOf(store.patch(ops.id, { name: "operations" }));
    expect(renamed).toEqual({
      ...ops,
      name: "operations",
      updatedBy: actorId,
      updatedAt: at.toISOString(),
    });
    const edited = valueOf(store.patch(ops.id, { source: dev.source }));
    expect(edited).toMatchObject({ name: "operations", source: dev.source });
    expect(valueOf(store.get(ops.id))).toEqual(edited);
  });

  it("replaces both fields, which a replace needs", () => {
    const store = storeOf();

    expect(valueOf(store.replace(ops.id, { name: "all", source: dev.source }))).toMatchObject({
      name: "all",
      source: dev.source,
    });
    expect(problemOf(store.replace(ops.id, { name: "all" }))).toMatchObject({
      type: invalidBody,
      errors: [{ pointer: "#/source" }],
    });
    expect(problemOf(store.replace(unknownId, { name: "x", source: permitAll }))).toMatchObject({
      status: 404,
    });
  });

  it("removes a policy", () => {
    const store = storeOf();

    expect(valueOf(store.remove(ops.id))).toBeUndefined();
    expect(problemOf(store.get(ops.id))).toMatchObject({ status: 404 });
    expect(problemOf(store.remove(ops.id))).toMatchObject({ status: 404 });
    expect(store.list(page).data).toEqual([dev]);
  });
});
