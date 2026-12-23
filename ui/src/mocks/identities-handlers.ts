import { http, HttpResponse } from "msw";

import { identityActions, isAllowed } from "@/mocks/personas.ts";
import { fieldsDenied, forbidden, problemResponse } from "@/mocks/problems.ts";
import { parsePage, readBody } from "@/mocks/requests.ts";

import type { IdentityResponse } from "@/api/gen/client/model/identityResponse.ts";
import type { IdentitiesStore } from "@/mocks/identities-store.ts";
import type { Actor } from "@/mocks/personas.ts";
import type { StoreResult } from "@/mocks/problems.ts";

const collectionPath = "*/api/v1/identities";
const resourcePath = `${collectionPath}/:id`;

// The fields of an identity that the body of a create and of an update may set.
const writableFields = {
  create: ["username", "displayName"],
  update: ["username", "displayName", "disabled"],
} as const;

// The fields of body that actor may not set on the identity with this id, or on a new one: each
// needs its own create or update action.
function deniedFields(
  actor: Actor,
  verb: "create" | "update",
  body: Record<string, unknown>,
  id?: string,
): Array<string> {
  return writableFields[verb].filter(
    (field) => body[field] !== undefined && !isAllowed(actor, `identity:${verb}:${field}`, id),
  );
}

// The handlers of the identities endpoints over store, for the mock API of `task ui:dev:mock`, as
// actor: every identity carries the actions that actor may do to it (allowedActions), and a write
// that actor may not do answers 403, a write of fields with fields-denied. Every identity is
// readable to every persona, and so is its username, which ?username= looks up. me in a path stands for actor. onDelete hears of each deleted identity,
// so that the stores that refer to identities drop what the API deletes with it.
export function createIdentitiesHandlers(
  store: IdentitiesStore,
  actor: () => Actor,
  onDelete: (id: string) => void = () => {},
) {
  const withActions = (identity: IdentityResponse): IdentityResponse => ({
    ...identity,
    allowedActions: identityActions(actor(), identity.id),
  });
  // The API's answer to a result: the identity in its envelope, or the problem.
  const identityResponse = (result: StoreResult<IdentityResponse>) =>
    result.ok
      ? HttpResponse.json({ data: withActions(result.value) })
      : problemResponse(result.problem);
  const idOf = (id: string) => (id === "me" ? actor().id : id);

  // Writes body's fields to the identity id with write, unless actor may not set them.
  const update = async (
    id: string,
    request: Request,
    write: (id: string, body: Record<string, unknown>) => StoreResult<IdentityResponse>,
  ) => {
    const body = await readBody(request);
    if (!body.ok) {
      return problemResponse(body.problem);
    }
    const existing = store.get(id);
    if (!existing.ok) {
      return problemResponse(existing.problem);
    }
    const denied = deniedFields(actor(), "update", body.value, id);
    return denied.length > 0
      ? problemResponse(fieldsDenied(denied))
      : identityResponse(write(id, body.value));
  };

  return [
    http.get(collectionPath, ({ request }) => {
      const url = new URL(request.url);
      const page = parsePage(url);
      if (!page.ok) {
        return problemResponse(page.problem);
      }
      const { data, pagination } = store.list(
        page.value,
        url.searchParams.get("username") ?? undefined,
      );
      return HttpResponse.json({ data: data.map(withActions), pagination });
    }),

    http.post(collectionPath, async ({ request }) => {
      const body = await readBody(request);
      if (!body.ok) {
        return problemResponse(body.problem);
      }
      const denied = deniedFields(actor(), "create", body.value);
      if (denied.length > 0) {
        return problemResponse(fieldsDenied(denied));
      }
      const result = store.create(body.value);
      if (!result.ok) {
        return problemResponse(result.problem);
      }
      const location = `${new URL(request.url).pathname}/${result.value.id}`;
      return HttpResponse.json(
        { data: withActions(result.value) },
        { status: 201, headers: { Location: location } },
      );
    }),

    http.get<{ id: string }>(resourcePath, ({ params }) =>
      identityResponse(store.get(idOf(params.id))),
    ),

    http.put<{ id: string }>(resourcePath, ({ params, request }) =>
      update(idOf(params.id), request, store.replace),
    ),

    http.patch<{ id: string }>(resourcePath, ({ params, request }) =>
      update(idOf(params.id), request, store.patch),
    ),

    http.delete<{ id: string }>(resourcePath, ({ params }) => {
      const id = idOf(params.id);
      const existing = store.get(id);
      if (!existing.ok) {
        return problemResponse(existing.problem);
      }
      if (!isAllowed(actor(), "identity:delete", id)) {
        return problemResponse(forbidden);
      }
      const result = store.remove(id);
      if (!result.ok) {
        return problemResponse(result.problem);
      }
      onDelete(id);
      return new HttpResponse(null, { status: 204 });
    }),
  ];
}
