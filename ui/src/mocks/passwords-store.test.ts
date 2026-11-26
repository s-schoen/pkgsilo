import { describe, expect, it } from "vitest";

import { fixedPassword, fixedPasswords } from "@/mocks/credentials-data.ts";
import { adminId, fixedIdentities, readerId, selfId } from "@/mocks/identities-data.ts";
import { createPasswordsStore } from "@/mocks/passwords-store.ts";

const now = new Date("2026-11-26T12:00:00Z");
const later = new Date("2026-11-27T08:00:00Z");
const identityId = "00000000-0000-4000-8000-0000000000aa";

describe("fixedPasswords", () => {
  const passwords = fixedPasswords(now);

  it("gives most fixed identities a password, the personas' among them, but not all", () => {
    expect(passwords.size).toBeGreaterThan(fixedIdentities.length / 2);
    expect(passwords.size).toBeLessThan(fixedIdentities.length);
    for (const id of [adminId, readerId, selfId]) {
      expect(passwords.get(id)?.password).toBe(fixedPassword);
    }
  });

  it("sets each password in the past", () => {
    for (const { setAt } of passwords.values()) {
      expect(new Date(setAt).getTime()).toBeLessThan(now.getTime());
    }
  });
});

describe("createPasswordsStore", () => {
  const storeOf = () =>
    createPasswordsStore({
      passwords: new Map([[identityId, { setAt: now.toISOString(), password: "old" }]]),
      now: () => later,
    });

  it("gets a password, and nothing for an identity without one", () => {
    const store = storeOf();

    expect(store.get(identityId)).toEqual({ setAt: now.toISOString(), password: "old" });
    expect(store.get(adminId)).toBeUndefined();
  });

  it("sets a password now, whether the identity has one or not", () => {
    const store = storeOf();

    expect(store.set(identityId, "new")).toEqual({ setAt: later.toISOString(), password: "new" });
    expect(store.set(adminId, "first").setAt).toBe(later.toISOString());
    expect(store.get(adminId)?.password).toBe("first");
  });

  it("matches only the identity's password", () => {
    const store = storeOf();

    expect(store.matches(identityId, "old")).toBe(true);
    expect(store.matches(identityId, "wrong")).toBe(false);
    expect(store.matches(adminId, "")).toBe(false);
  });

  it("removes a password once", () => {
    const store = storeOf();

    expect(store.remove(identityId)).toBe(true);
    expect(store.get(identityId)).toBeUndefined();
    expect(store.remove(identityId)).toBe(false);
  });

  it("starts with the fixed passwords", () => {
    expect(createPasswordsStore().get(adminId)?.password).toBe(fixedPassword);
  });
});
