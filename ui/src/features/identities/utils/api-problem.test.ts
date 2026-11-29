import { describe, expect, it } from "vitest";

import {
  invalidBodyMembers,
  isCurrentPasswordRejected,
  problemTypes,
} from "@/features/identities/utils/api-problem.ts";

function invalidBody(...pointers: Array<string>) {
  return {
    status: 422,
    info: { type: problemTypes.invalidBody, errors: pointers.map((pointer) => ({ pointer })) },
  };
}

describe("invalidBodyMembers", () => {
  it("names the members that a 422 invalid-body points to", () => {
    expect(invalidBodyMembers(invalidBody("#/name", "#/expiresAt"))).toEqual(["name", "expiresAt"]);
  });

  it("names none for another failure", () => {
    expect(invalidBodyMembers({ status: 403, info: { type: "about:blank" } })).toEqual([]);
    expect(invalidBodyMembers({ status: 422, info: { type: "about:blank" } })).toEqual([]);
    expect(invalidBodyMembers(new Error("network"))).toEqual([]);
    expect(invalidBodyMembers(undefined)).toEqual([]);
  });
});

describe("isCurrentPasswordRejected", () => {
  it("tells a rejected current password from another invalid member", () => {
    expect(isCurrentPasswordRejected(invalidBody("#/currentPassword"))).toBe(true);
    expect(isCurrentPasswordRejected(invalidBody("#/newPassword"))).toBe(false);
  });
});
