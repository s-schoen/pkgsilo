import { http, HttpResponse } from "msw";

import { isAllowed, signingKeyActions } from "@/mocks/personas.ts";
import { fieldsDenied, forbiddenWith, problemResponse } from "@/mocks/problems.ts";
import { parsePage, readBody } from "@/mocks/requests.ts";
import { signingKeyNotFound } from "@/mocks/signing-keys-store.ts";

import type { Problem } from "@/api/gen/client/model/problem.ts";
import type { SigningKeyResponse } from "@/api/gen/client/model/signingKeyResponse.ts";
import type { Actor } from "@/mocks/personas.ts";
import type { StoreResult } from "@/mocks/problems.ts";
import type { SigningKeysStore, SigningKeyWrite } from "@/mocks/signing-keys-store.ts";

const collectionPath = "*/api/v1/signing-keys";
const importPath = `${collectionPath}/import`;
const resourcePath = `${collectionPath}/:id`;
const exportPath = `${resourcePath}/export`;

const forbidden = forbiddenWith("The policies do not allow this action on the signing key.");

// The fields that each write sets, by the body's member that sets them: a generation's userName
// and userEmail make the field userIds, whose action the API names after userName; an import's
// private key and passphrase aren't fields.
const writeFields: Record<SigningKeyWrite, ReadonlyArray<[member: string, field: string]>> = {
  generate: [
    ["name", "name"],
    ["description", "description"],
    ["userName", "userIds"],
    ["expiresAt", "expiresAt"],
  ],
  import: [
    ["name", "name"],
    ["description", "description"],
  ],
  replace: [
    ["name", "name"],
    ["description", "description"],
    ["expiresAt", "expiresAt"],
  ],
  patch: [
    ["name", "name"],
    ["description", "description"],
    ["expiresAt", "expiresAt"],
  ],
};

// The handlers of the signing key endpoints over keys, for the mock API of `task ui:dev:mock`, as
// actor: every key carries the actions that actor may do to it (allowedActions), a key that actor
// may not read answers like a missing one, a delete or an export that it may not do 403, a write of
// a field that it may not set fields-denied. They check in the API's order: the body, the key, the
// fields, then what the store checks: the import's key, the expiry, the name's and the
// fingerprint's uniqueness, and the repositories that link a deleted key. ?name= keeps only the key
// with that name, as the API's filter does for an actor that may read the names, as every persona
// may.
export function createSigningKeysHandlers(keys: SigningKeysStore, actor: () => Actor) {
  const allows = (action: string, id?: string) => isAllowed(actor(), action, id);
  const withActions = (key: SigningKeyResponse): SigningKeyResponse => ({
    ...key,
    allowedActions: signingKeyActions(actor(), key.id),
  });
  // The API's answer to a result: the key in its envelope, or the problem.
  const keyResponse = (result: StoreResult<SigningKeyResponse>) =>
    result.ok
      ? HttpResponse.json({ data: withActions(result.value) })
      : problemResponse(result.problem);

  // The problem of the key id, unless it exists, actor may read it and, if given, do action.
  const checkKey = (id: string, action?: string): Problem | undefined => {
    if (!keys.get(id).ok || !allows("signingkey:read", id)) {
      return signingKeyNotFound;
    }
    return action === undefined || allows(action, id) ? undefined : forbidden;
  };

  // The fields-denied of the fields that body sets but actor may not with write, if any, named by
  // the members that set them. A generation, an import or a patch sets only the fields its body
  // holds, a patch's null expiry included; a replace sets every field, even those its body lacks.
  const deniedFields = (
    body: Record<string, unknown>,
    write: SigningKeyWrite,
    id?: string,
  ): Problem | undefined => {
    const verb = write === "replace" || write === "patch" ? "update" : "create";
    const sets = (member: string) =>
      write === "replace" ||
      (write === "patch" ? body[member] !== undefined : body[member] != null);
    const denied = writeFields[write]
      .filter(([member, field]) => sets(member) && !allows(`signingkey:${verb}:${field}`, id))
      .map(([member]) => member);
    return denied.length === 0 ? undefined : fieldsDenied(denied);
  };

  // Makes a key from the request's body with write, unless the body is invalid or actor may not set
  // its fields, and answers it with its Location.
  const create = async (
    request: Request,
    kind: "generate" | "import",
    make: (body: Record<string, unknown>) => StoreResult<SigningKeyResponse>,
  ) => {
    const body = await readBody(request);
    if (!body.ok) {
      return problemResponse(body.problem);
    }
    const problem = keys.check(body.value, kind) ?? deniedFields(body.value, kind);
    if (problem !== undefined) {
      return problemResponse(problem);
    }
    const result = make(body.value);
    if (!result.ok) {
      return problemResponse(result.problem);
    }
    // An import's key lives in the collection, as a generated one does.
    const collection = new URL(request.url).pathname.replace(/\/import$/, "");
    const location = `${collection}/${result.value.id}`;
    return HttpResponse.json(
      { data: withActions(result.value) },
      { status: 201, headers: { Location: location } },
    );
  };

  // Writes body to the key id with write, unless the body is invalid, the key isn't there or actor
  // may not set its fields.
  const update = async (
    id: string,
    request: Request,
    kind: "replace" | "patch",
    write: (id: string, body: Record<string, unknown>) => StoreResult<SigningKeyResponse>,
  ) => {
    const body = await readBody(request);
    if (!body.ok) {
      return problemResponse(body.problem);
    }
    const problem =
      keys.check(body.value, kind) ?? checkKey(id) ?? deniedFields(body.value, kind, id);
    return problem === undefined ? keyResponse(write(id, body.value)) : problemResponse(problem);
  };

  return [
    http.get(collectionPath, ({ request }) => {
      const url = new URL(request.url);
      const page = parsePage(url);
      if (!page.ok) {
        return problemResponse(page.problem);
      }
      const { data, pagination } = keys.list(
        page.value,
        (key) => allows("signingkey:read", key.id),
        url.searchParams.get("name") ?? undefined,
      );
      return HttpResponse.json({ data: data.map(withActions), pagination });
    }),

    http.post(collectionPath, ({ request }) => create(request, "generate", keys.generate)),

    http.post(importPath, ({ request }) => create(request, "import", keys.importKey)),

    http.get<{ id: string }>(resourcePath, ({ params }) => {
      const missing = checkKey(params.id);
      return missing === undefined ? keyResponse(keys.get(params.id)) : problemResponse(missing);
    }),

    http.put<{ id: string }>(resourcePath, ({ params, request }) =>
      update(params.id, request, "replace", keys.replace),
    ),

    http.patch<{ id: string }>(resourcePath, ({ params, request }) =>
      update(params.id, request, "patch", keys.patch),
    ),

    http.delete<{ id: string }>(resourcePath, ({ params }) => {
      const problem = checkKey(params.id, "signingkey:delete");
      if (problem !== undefined) {
        return problemResponse(problem);
      }
      const result = keys.remove(params.id);
      return result.ok ? new HttpResponse(null, { status: 204 }) : problemResponse(result.problem);
    }),

    http.post<{ id: string }>(exportPath, ({ params }) => {
      const problem = checkKey(params.id, "signingkey:export");
      if (problem !== undefined) {
        return problemResponse(problem);
      }
      const result = keys.exportKey(params.id);
      return result.ok
        ? HttpResponse.json(
            { data: { privateKey: result.value } },
            { headers: { "Cache-Control": "no-store" } },
          )
        : problemResponse(result.problem);
    }),
  ];
}
