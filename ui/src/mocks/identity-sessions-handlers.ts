import { http, HttpResponse } from "msw";

import { isAllowed, sessionActions } from "@/mocks/personas.ts";
import { forbiddenWith, problemResponse } from "@/mocks/problems.ts";
import { pageOf, parsePage } from "@/mocks/requests.ts";

import type { Problem } from "@/api/gen/client/model/problem.ts";
import type { SessionResponse } from "@/api/gen/client/model/sessionResponse.ts";
import type { IdentitiesStore } from "@/mocks/identities-store.ts";
import type { Actor } from "@/mocks/personas.ts";
import type { SessionRecord } from "@/mocks/sessions-data.ts";
import type { SessionsStore } from "@/mocks/sessions-store.ts";

const collectionPath = "*/api/v1/identities/:identityId/sessions";
const resourcePath = `${collectionPath}/:id`;

// The problems of the API's sessions (feature/session/api/errors.go).
const sessionNotFound: Problem = {
  type: "https://pkgsilo/problems/session-not-found",
  title: "Session not found",
  status: 404,
  detail: "The identity has no session with this ID.",
};

const forbidden = forbiddenWith("The policies do not allow this action on the session.");

// The handlers of the endpoints of an identity's sessions over sessions, for the mock API of
// `task ui:dev:mock`, as actor: every session carries the actions that actor may do to it
// (allowedActions), a session that actor may not read answers like a missing one, and ending one
// that it may not end 403. Each identity must be one of identities'; me in a path stands for actor.
// Logging in and /sessions/current are session-handlers.ts's.
export function createIdentitySessionsHandlers(
  sessions: SessionsStore,
  identities: IdentitiesStore,
  actor: () => Actor,
) {
  const readable = (session: SessionRecord) =>
    isAllowed(actor(), "session:read", session.identityId);

  // The session's response, with the actions that actor may do to it. Every persona that may read
  // a session may read each of its fields.
  const sessionResponse = (session: SessionRecord): SessionResponse => ({
    ...session,
    allowedActions: sessionActions(actor(), session.identityId),
  });

  // The id of the path's identity, or the problem if there's no such identity.
  const identityOf = (id: string): { ok: true; id: string } | { ok: false; problem: Problem } => {
    const identityId = id === "me" ? actor().id : id;
    const identity = identities.get(identityId);
    return identity.ok ? { ok: true, id: identityId } : identity;
  };

  // The readable session with this id of the path's identity, or the problem.
  const sessionOf = (
    identityId: string,
    id: string,
  ): { ok: true; session: SessionRecord } | { ok: false; problem: Problem } => {
    const identity = identityOf(identityId);
    if (!identity.ok) {
      return identity;
    }
    const session = sessions.get(identity.id, id);
    return session !== undefined && readable(session)
      ? { ok: true, session }
      : { ok: false, problem: sessionNotFound };
  };

  return [
    http.get<{ identityId: string }>(collectionPath, ({ params, request }) => {
      const identity = identityOf(params.identityId);
      if (!identity.ok) {
        return problemResponse(identity.problem);
      }
      const page = parsePage(new URL(request.url));
      if (!page.ok) {
        return problemResponse(page.problem);
      }
      const { data, pagination } = pageOf(sessions.list(identity.id).filter(readable), page.value);
      return HttpResponse.json({ data: data.map(sessionResponse), pagination });
    }),

    http.get<{ identityId: string; id: string }>(resourcePath, ({ params }) => {
      const found = sessionOf(params.identityId, params.id);
      return found.ok
        ? HttpResponse.json({ data: sessionResponse(found.session) })
        : problemResponse(found.problem);
    }),

    http.delete<{ identityId: string; id: string }>(resourcePath, ({ params }) => {
      const found = sessionOf(params.identityId, params.id);
      if (!found.ok) {
        return problemResponse(found.problem);
      }
      const { identityId, id } = found.session;
      if (!isAllowed(actor(), "session:delete", identityId)) {
        return problemResponse(forbidden);
      }
      sessions.remove(identityId, id);
      return new HttpResponse(null, { status: 204 });
    }),
  ];
}
