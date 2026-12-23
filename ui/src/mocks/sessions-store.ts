import { fixedSessions } from "@/mocks/sessions-data.ts";

import type { SessionRecord } from "@/mocks/sessions-data.ts";

// The sessions of identities, as the API stores them, in the order of their logins. Who may do
// what, the handlers check (identity-sessions-handlers.ts).
export type SessionsStore = {
  // The sessions of the identity with this id, the oldest login first.
  list: (identityId: string) => Array<SessionRecord>;
  // The session with this id of the identity with identityId, if it has one.
  get: (identityId: string, id: string) => SessionRecord | undefined;
  // Logs the identity with identityId in with a client of this user agent.
  create: (identityId: string, userAgent: string) => SessionRecord;
  // Marks the session with this id as used now.
  touch: (id: string) => void;
  // Ends the session with this id of the identity with identityId, and reports whether it had it.
  remove: (identityId: string, id: string) => boolean;
  // Ends every session of the identity with this id.
  removeAll: (identityId: string) => void;
  // The ids of the identities that have a session.
  identityIds: () => Array<string>;
};

export type SessionsStoreOptions = {
  // The sessions that the store starts with: fixedSessions by default.
  sessions?: ReadonlyArray<SessionRecord>;
  // The time of a login or a use: the clock by default.
  now?: () => Date;
  // The id of a new session: a random UUID by default.
  newId?: () => string;
};

// How long a new session lasts: a year, so that it never expires during a dev session.
const maxAge = 365 * 24 * 60 * 60 * 1000;

// The address of a new session's client: the dev server's own machine.
const localIp = "127.0.0.1";

// An in-memory store of sessions for the mock API of `task ui:dev:mock`.
export function createSessionsStore(options: SessionsStoreOptions = {}): SessionsStore {
  const { now = () => new Date(), newId = () => crypto.randomUUID() } = options;
  const sessions = new Map(
    (options.sessions ?? fixedSessions(now())).map(
      (session) => [session.id, { ...session }] as const,
    ),
  );

  return {
    list: (identityId) =>
      [...sessions.values()]
        .filter((session) => session.identityId === identityId)
        .map((session) => ({ ...session })),

    get: (identityId, id) => {
      const session = sessions.get(id);
      return session?.identityId === identityId ? { ...session } : undefined;
    },

    create: (identityId, userAgent) => {
      const at = now();
      const session: SessionRecord = {
        id: newId(),
        identityId,
        createdAt: at.toISOString(),
        lastSeenAt: at.toISOString(),
        expiresAt: new Date(at.getTime() + maxAge).toISOString(),
        clientIp: localIp,
        userAgent,
      };
      sessions.set(session.id, session);
      return { ...session };
    },

    touch: (id) => {
      const session = sessions.get(id);
      if (session !== undefined) {
        sessions.set(id, { ...session, lastSeenAt: now().toISOString() });
      }
    },

    remove: (identityId, id) => sessions.get(id)?.identityId === identityId && sessions.delete(id),

    removeAll: (identityId) => {
      for (const session of sessions.values()) {
        if (session.identityId === identityId) {
          sessions.delete(session.id);
        }
      }
    },

    identityIds: () => [...new Set([...sessions.values()].map(({ identityId }) => identityId))],
  };
}
