import { http, HttpResponse } from "msw";

import { isAllowed, passwordActions } from "@/mocks/personas.ts";
import { forbiddenWith, invalidBody, memberPointer, problemResponse } from "@/mocks/problems.ts";
import { readBody } from "@/mocks/requests.ts";
import { requireActor } from "@/mocks/session-handlers.ts";

import type { PasswordResponse } from "@/api/gen/client/model/passwordResponse.ts";
import type { Problem } from "@/api/gen/client/model/problem.ts";
import type { PasswordRecord } from "@/mocks/credentials-data.ts";
import type { IdentitiesStore } from "@/mocks/identities-store.ts";
import type { PasswordsStore } from "@/mocks/passwords-store.ts";
import type { Actor } from "@/mocks/personas.ts";
import type { MockSession } from "@/mocks/session.ts";

const path = "*/api/v1/identities/:id/password";

// The problems of the API's passwords (feature/password/api/errors.go).
const passwordNotFound: Problem = {
  type: "https://pkgsilo/problems/password-not-found",
  title: "Password not found",
  status: 404,
  detail: "The identity has no password.",
};

const forbidden = forbiddenWith("The policies do not allow this action on the password.");

const currentPasswordRequired = invalidBody([
  { pointer: memberPointer("currentPassword"), detail: "is required to change the password" },
]);

const wrongCurrentPassword = invalidBody([
  { pointer: memberPointer("currentPassword"), detail: "does not match the current password" },
]);

// The errors of a SetPasswordRequest: newPassword must be a string that isn't empty, and
// currentPassword, if present, a string.
function validate(body: Record<string, unknown>): Problem | undefined {
  const { newPassword, currentPassword } = body;
  if (typeof newPassword !== "string" && newPassword !== undefined && newPassword !== null) {
    return invalidBody([{ pointer: memberPointer("newPassword"), detail: "must be a string" }]);
  }
  if (currentPassword !== undefined && typeof currentPassword !== "string") {
    return invalidBody([{ pointer: memberPointer("currentPassword"), detail: "must be a string" }]);
  }
  if (typeof newPassword !== "string" || newPassword === "") {
    return invalidBody([{ pointer: memberPointer("newPassword"), detail: "cannot be blank" }]);
  }
  return undefined;
}

// Whether actor may set the password of the identity with this id to body's newPassword, whether it
// has one (current) or not: the problem if not, as the API's service decides it. An actor that may
// reset it needs no current password; one that may only change it needs the right one, and only a
// reset sets a first password.
function checkSet(
  actor: Actor,
  identityId: string,
  current: PasswordRecord | undefined,
  currentPassword: unknown,
  passwords: PasswordsStore,
): Problem | undefined {
  const readable = isAllowed(actor, "password:read", identityId);
  if (current !== undefined && !readable) {
    return passwordNotFound;
  }
  if (isAllowed(actor, "password:reset", identityId)) {
    return undefined;
  }
  if (current === undefined) {
    return passwordNotFound;
  }
  if (!isAllowed(actor, "password:change", identityId)) {
    return forbidden;
  }
  if (typeof currentPassword !== "string") {
    return currentPasswordRequired;
  }
  return passwords.matches(identityId, currentPassword) ? undefined : wrongCurrentPassword;
}

// The handlers of the password endpoints over passwords, for the mock API of `task ui:dev:mock`, as
// session's actor: a password that the actor may not read answers like a missing one, and a write
// that it may not do 403, as the API's do. Setting or deleting the password of the signed-in
// identity signs it out, as the API ends every session of the identity. Each identity must be one
// of identities'; me in a path stands for the actor.
export function createPasswordsHandlers(
  passwords: PasswordsStore,
  identities: IdentitiesStore,
  session: MockSession,
) {
  const actor = () => requireActor(session);

  // The password's response, with the actions that actor may do to it; empty if it may not read it.
  const passwordResponse = (identityId: string, record: PasswordRecord): PasswordResponse =>
    isAllowed(actor(), "password:read", identityId)
      ? { setAt: record.setAt, allowedActions: passwordActions(actor(), identityId) }
      : {};

  // The id of the path's identity, or the problem if there's no such identity.
  const identityOf = (id: string): { ok: true; id: string } | { ok: false; problem: Problem } => {
    const identityId = id === "me" ? actor().id : id;
    const identity = identities.get(identityId);
    return identity.ok ? { ok: true, id: identityId } : identity;
  };

  // Ends the session if the identity with this id is the signed-in one.
  const endSessionsOf = (identityId: string) => {
    if (identityId === actor().id) {
      session.signOut();
    }
  };

  return [
    http.get<{ id: string }>(path, ({ params }) => {
      const identity = identityOf(params.id);
      if (!identity.ok) {
        return problemResponse(identity.problem);
      }
      const record = passwords.get(identity.id);
      if (record === undefined || !isAllowed(actor(), "password:read", identity.id)) {
        return problemResponse(passwordNotFound);
      }
      return HttpResponse.json({ data: passwordResponse(identity.id, record) });
    }),

    // The API checks the body before it looks the identity up, as its handler decodes the body
    // before it calls the service.
    http.put<{ id: string }>(path, async ({ params, request }) => {
      const body = await readBody(request);
      if (!body.ok) {
        return problemResponse(body.problem);
      }
      const invalid = validate(body.value);
      if (invalid !== undefined) {
        return problemResponse(invalid);
      }
      const identity = identityOf(params.id);
      if (!identity.ok) {
        return problemResponse(identity.problem);
      }
      const denied = checkSet(
        actor(),
        identity.id,
        passwords.get(identity.id),
        body.value.currentPassword,
        passwords,
      );
      if (denied !== undefined) {
        return problemResponse(denied);
      }
      const record = passwords.set(identity.id, String(body.value.newPassword));
      // The response holds what actor may read, before its session may end.
      const response = passwordResponse(identity.id, record);
      endSessionsOf(identity.id);
      return HttpResponse.json({ data: response });
    }),

    http.delete<{ id: string }>(path, ({ params }) => {
      const identity = identityOf(params.id);
      if (!identity.ok) {
        return problemResponse(identity.problem);
      }
      if (
        passwords.get(identity.id) === undefined ||
        !isAllowed(actor(), "password:read", identity.id)
      ) {
        return problemResponse(passwordNotFound);
      }
      if (!isAllowed(actor(), "password:delete", identity.id)) {
        return problemResponse(forbidden);
      }
      passwords.remove(identity.id);
      endSessionsOf(identity.id);
      return new HttpResponse(null, { status: 204 });
    }),
  ];
}
