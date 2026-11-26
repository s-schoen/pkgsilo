import { http, HttpResponse } from "msw";

import { apiKeyActions, isAllowed } from "@/mocks/personas.ts";
import { fieldsDenied, forbiddenWith, problemResponse } from "@/mocks/problems.ts";
import { pageOf, parsePage, readBody } from "@/mocks/requests.ts";

import type { KeyResponse } from "@/api/gen/client/model/keyResponse.ts";
import type { Problem } from "@/api/gen/client/model/problem.ts";
import type { APIKeysStore } from "@/mocks/api-keys-store.ts";
import type { APIKeyRecord } from "@/mocks/credentials-data.ts";
import type { IdentitiesStore } from "@/mocks/identities-store.ts";
import type { Actor } from "@/mocks/personas.ts";

const collectionPath = "*/api/v1/identities/:identityId/api-keys";
const resourcePath = `${collectionPath}/:id`;

// The problems of the API's API keys (feature/apikey/api/errors.go).
const apiKeyNotFound: Problem = {
  type: "https://pkgsilo/problems/api-key-not-found",
  title: "API key not found",
  status: 404,
  detail: "The identity has no API key with this ID.",
};

const forbidden = forbiddenWith("The policies do not allow this action on the API key.");

// The fields of a new API key that a request's body may set, each with its own create action.
// Leaving out the expiry, or null, needs no access to it.
const writableFields = ["name", "expiresAt"] as const;

// The handlers of the API key endpoints over keys, for the mock API of `task ui:dev:mock`, as
// actor: every key carries the actions that actor may do to it (allowedActions), a key that actor
// may not read answers like a missing one, and a write that it may not do 403, a create of fields
// with fields-denied. Each identity must be one of identities'; me in a path stands for actor.
export function createAPIKeysHandlers(
  keys: APIKeysStore,
  identities: IdentitiesStore,
  actor: () => Actor,
) {
  const readable = (key: APIKeyRecord) => isAllowed(actor(), "apikey:read", key.identityId);

  // The key's response, with the actions that actor may do to it. Every persona that may read a
  // key may read each of its fields.
  const keyResponse = (key: APIKeyRecord): KeyResponse => ({
    ...key,
    allowedActions: apiKeyActions(actor(), key.identityId),
  });

  // The id of the path's identity, or the problem if there's no such identity.
  const identityOf = (id: string): { ok: true; id: string } | { ok: false; problem: Problem } => {
    const identityId = id === "me" ? actor().id : id;
    const identity = identities.get(identityId);
    return identity.ok ? { ok: true, id: identityId } : identity;
  };

  // The readable key with this id of the path's identity, or the problem.
  const keyOf = (
    identityId: string,
    id: string,
  ): { ok: true; key: APIKeyRecord } | { ok: false; problem: Problem } => {
    const identity = identityOf(identityId);
    if (!identity.ok) {
      return identity;
    }
    const key = keys.get(identity.id, id);
    return key !== undefined && readable(key)
      ? { ok: true, key }
      : { ok: false, problem: apiKeyNotFound };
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
      const { data, pagination } = pageOf(keys.list(identity.id).filter(readable), page.value);
      return HttpResponse.json({ data: data.map(keyResponse), pagination });
    }),

    // The API checks the body before it looks the identity up, as its handler decodes the body
    // before it calls the service.
    http.post<{ identityId: string }>(collectionPath, async ({ params, request }) => {
      const body = await readBody(request);
      if (!body.ok) {
        return problemResponse(body.problem);
      }
      const invalid = keys.check(body.value);
      if (invalid !== undefined) {
        return problemResponse(invalid);
      }
      const identity = identityOf(params.identityId);
      if (!identity.ok) {
        return problemResponse(identity.problem);
      }
      const denied = writableFields.filter(
        (field) =>
          body.value[field] != null && !isAllowed(actor(), `apikey:create:${field}`, identity.id),
      );
      if (denied.length > 0) {
        return problemResponse(fieldsDenied(denied));
      }
      const created = keys.create(identity.id, body.value, actor().id);
      if (!created.ok) {
        return problemResponse(created.problem);
      }
      const { record, key } = created.value;
      const response = readable(record) ? { ...keyResponse(record), key } : { id: record.id, key };
      return HttpResponse.json(
        { data: response },
        {
          status: 201,
          headers: {
            Location: `${new URL(request.url).pathname}/${record.id}`,
            "Cache-Control": "no-store",
          },
        },
      );
    }),

    http.get<{ identityId: string; id: string }>(resourcePath, ({ params }) => {
      const found = keyOf(params.identityId, params.id);
      return found.ok
        ? HttpResponse.json({ data: keyResponse(found.key) })
        : problemResponse(found.problem);
    }),

    http.delete<{ identityId: string; id: string }>(resourcePath, ({ params }) => {
      const found = keyOf(params.identityId, params.id);
      if (!found.ok) {
        return problemResponse(found.problem);
      }
      if (!isAllowed(actor(), "apikey:delete", found.key.identityId)) {
        return problemResponse(forbidden);
      }
      keys.remove(found.key.identityId, found.key.id);
      return new HttpResponse(null, { status: 204 });
    }),
  ];
}
