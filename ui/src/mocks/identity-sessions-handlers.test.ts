import { describe, expect, it } from "vitest";

import {
  deleteSession,
  getSession,
  listSessions,
} from "@/api/gen/client/identity-sessions/identity-sessions.ts";
import { adminId, readerId, selfId } from "@/mocks/identities-data.ts";
import { createIdentitiesStore } from "@/mocks/identities-store.ts";
import { createIdentitySessionsHandlers } from "@/mocks/identity-sessions-handlers.ts";
import { fixedSessions } from "@/mocks/sessions-data.ts";
import { createSessionsStore } from "@/mocks/sessions-store.ts";
import { errorOf } from "@/test/api-error.ts";
import { server } from "@/test/server.ts";

import type { Actor } from "@/mocks/personas.ts";

const admin: Actor = { id: adminId, persona: "admin" };
const reader: Actor = { id: readerId, persona: "reader" };
const self: Actor = { id: selfId, persona: "self" };

const unknownId = "00000000-0000-4000-8000-0000000000ff";

// Serves the fixed sessions to actor.
function serveAs(actor: Actor) {
  const identities = createIdentitiesStore({ actorId: () => actor.id });
  server.use(...createIdentitySessionsHandlers(createSessionsStore(), identities, () => actor));
}

// The ids of the fixed sessions of the identity with this id.
const idsOf = (identityId: string) =>
  fixedSessions(new Date())
    .filter((session) => session.identityId === identityId)
    .map(({ id }) => id);

const sessionNotFound = {
  status: 404,
  info: { type: "https://pkgsilo/problems/session-not-found" },
};

// The handlers over the fixed sessions, through the generated client, as the UI calls them.
describe("createIdentitySessionsHandlers", () => {
  it("lists an identity's sessions in pages, with the actions the admin may do", async () => {
    serveAs(admin);

    const first = await listSessions("me", { offset: 0, limit: 2 });
    const all = await listSessions(adminId);

    expect(first.data.data.map(({ id }) => id)).toEqual(idsOf(adminId).slice(0, 2));
    expect(first.data.pagination).toEqual({ offset: 0, limit: 2, nextOffset: 2 });
    expect(all.data.data.map(({ id }) => id)).toEqual(idsOf(adminId));
    expect(all.data.data[0]).toMatchObject({
      identityId: adminId,
      allowedActions: ["session:delete"],
    });
  });

  it("answers an unknown identity with 404, and an invalid page with 400", async () => {
    serveAs(admin);

    expect(await errorOf(listSessions(unknownId))).toMatchObject({
      status: 404,
      info: { type: "https://pkgsilo/problems/identity-not-found" },
    });
    expect((await errorOf(listSessions(adminId, { limit: 101 }))).status).toBe(400);
  });

  it("ends a session, which then answers 404, as another identity's does", async () => {
    serveAs(admin);
    const [id] = idsOf(selfId);

    expect(await errorOf(getSession(adminId, id))).toMatchObject(sessionNotFound);
    expect((await deleteSession(selfId, id)).status).toBe(204);
    expect(await errorOf(getSession(selfId, id))).toMatchObject(sessionNotFound);
    expect(await errorOf(deleteSession(selfId, id))).toMatchObject(sessionNotFound);
  });

  it("lets the reader read sessions, but end none", async () => {
    serveAs(reader);
    const [id] = idsOf(readerId);

    expect((await getSession("me", id)).data.data.allowedActions).toEqual([]);
    expect((await errorOf(deleteSession("me", id))).status).toBe(403);
  });

  it("lets self end only its own sessions", async () => {
    serveAs(self);
    const [own] = idsOf(selfId);
    const [other] = idsOf(adminId);

    expect((await deleteSession("me", own)).status).toBe(204);
    expect((await getSession(adminId, other)).data.data.allowedActions).toEqual([]);
    expect((await errorOf(deleteSession(adminId, other))).status).toBe(403);
  });
});
