import { describe, expect, it } from "vitest";

import { adminId, fixedIdentities, readerId, selfId } from "@/mocks/identities-data.ts";
import { fixedSessions } from "@/mocks/sessions-data.ts";
import { createSessionsStore } from "@/mocks/sessions-store.ts";

import type { SessionRecord } from "@/mocks/sessions-data.ts";

const now = new Date("2026-12-23T12:00:00Z");
const newId = "00000000-0000-4000-8000-0000000000bb";

const laptop: SessionRecord = {
  id: "00000000-0000-4000-8000-0000000000d1",
  identityId: adminId,
  createdAt: "2026-12-23T08:00:00.000Z",
  lastSeenAt: "2026-12-23T11:30:00.000Z",
  expiresAt: "2026-12-24T08:00:00.000Z",
  clientIp: "192.0.2.1",
  userAgent: "Laptop",
};
const phone: SessionRecord = {
  ...laptop,
  id: "00000000-0000-4000-8000-0000000000d2",
  identityId: selfId,
  userAgent: "Phone",
};

function storeOf() {
  return createSessionsStore({ sessions: [laptop, phone], now: () => now, newId: () => newId });
}

describe("fixedSessions", () => {
  const sessions = fixedSessions(now);

  it("gives each persona sessions, of enabled identities only", () => {
    const owners = new Set(sessions.map(({ identityId }) => identityId));

    expect([...owners]).toEqual(expect.arrayContaining([adminId, readerId, selfId]));
    for (const owner of owners) {
      expect(fixedIdentities.find(({ id }) => id === owner)?.disabled).toBe(false);
    }
  });

  it("holds unique, active sessions in the order of their logins", () => {
    expect(new Set(sessions.map(({ id }) => id)).size).toBe(sessions.length);
    expect(sessions.map(({ createdAt }) => createdAt)).toEqual(
      sessions.map(({ createdAt }) => createdAt).toSorted(),
    );
    for (const { createdAt, lastSeenAt, expiresAt } of sessions) {
      expect(Date.parse(lastSeenAt)).toBeGreaterThan(Date.parse(createdAt));
      expect(Date.parse(lastSeenAt)).toBeLessThan(now.getTime());
      expect(Date.parse(expiresAt)).toBeGreaterThan(now.getTime());
    }
  });

  it("stays the same across loads", () => {
    expect(fixedSessions(now)).toEqual(sessions);
  });
});

describe("createSessionsStore", () => {
  it("lists and gets an identity's sessions only", () => {
    const store = storeOf();

    expect(store.list(adminId)).toEqual([laptop]);
    expect(store.get(adminId, laptop.id)).toEqual(laptop);
    expect(store.get(selfId, laptop.id)).toBeUndefined();
    expect(store.identityIds()).toEqual([adminId, selfId]);
  });

  it("creates a session, last in the list, and marks it as used", () => {
    let time = now;
    const store = createSessionsStore({ sessions: [laptop], now: () => time, newId: () => newId });

    const created = store.create(adminId, "Browser");
    time = new Date("2026-12-23T13:00:00Z");
    store.touch(newId);

    expect(created).toMatchObject({
      id: newId,
      identityId: adminId,
      createdAt: now.toISOString(),
      lastSeenAt: now.toISOString(),
      userAgent: "Browser",
    });
    expect(store.list(adminId)).toEqual([
      laptop,
      { ...created, lastSeenAt: "2026-12-23T13:00:00.000Z" },
    ]);
  });

  it("removes one session of its identity, or all of them", () => {
    const store = storeOf();
    store.create(adminId, "Browser");

    expect(store.remove(selfId, laptop.id)).toBe(false);
    expect(store.remove(adminId, laptop.id)).toBe(true);
    expect(store.remove(adminId, laptop.id)).toBe(false);
    store.removeAll(adminId);

    expect(store.list(adminId)).toEqual([]);
    expect(store.list(selfId)).toEqual([phone]);
  });
});
