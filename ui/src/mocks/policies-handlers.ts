import { http, HttpResponse } from "msw";

import { isAllowed, policyActions } from "@/mocks/personas.ts";
import { policyNotFound } from "@/mocks/policies-store.ts";
import { fieldsDenied, forbiddenWith, problemResponse } from "@/mocks/problems.ts";
import { parsePage, readBody } from "@/mocks/requests.ts";

import type { PolicyResponse } from "@/api/gen/client/model/policyResponse.ts";
import type { Problem } from "@/api/gen/client/model/problem.ts";
import type { Actor } from "@/mocks/personas.ts";
import type { PoliciesStore } from "@/mocks/policies-store.ts";
import type { StoreResult } from "@/mocks/problems.ts";

const collectionPath = "*/api/v1/policies";
const resourcePath = `${collectionPath}/:id`;

const forbidden = forbiddenWith("The policies do not allow this action on the policy.");

const fields = ["name", "source"] as const;

// The handlers of the policy endpoints over policies, for the mock API of `task ui:dev:mock`, as
// actor: every policy carries the actions that actor may do to it (allowedActions), a policy that
// actor may not read answers like a missing one, a delete that it may not do 403, a write of a field
// that it may not set fields-denied. They check in the API's order: the body, the policy, the
// fields, then the source and the name's uniqueness, which the store checks. ?name= keeps only the
// policy with that name, as the API's filter does for an actor that may read the names, as every
// persona may.
export function createPoliciesHandlers(policies: PoliciesStore, actor: () => Actor) {
  const allows = (action: string, id?: string) => isAllowed(actor(), action, id);
  const withActions = (policy: PolicyResponse): PolicyResponse => ({
    ...policy,
    allowedActions: policyActions(actor(), policy.id),
  });
  // The API's answer to a result: the policy in its envelope, or the problem.
  const policyResponse = (result: StoreResult<PolicyResponse>) =>
    result.ok
      ? HttpResponse.json({ data: withActions(result.value) })
      : problemResponse(result.problem);

  // The problem of the policy id, unless it exists, actor may read it and, if given, do action.
  const checkPolicy = (id: string, action?: string): Problem | undefined => {
    if (!policies.get(id).ok || !allows("policy:read", id)) {
      return policyNotFound;
    }
    return action === undefined || allows(action, id) ? undefined : forbidden;
  };

  // The fields-denied of the fields that body sets but actor may not with verb (create or
  // update), if any. A create or replace sets every field, even those its body lacks.
  const deniedFields = (
    body: Record<string, unknown>,
    partial: boolean,
    verb: "create" | "update",
    id?: string,
  ): Problem | undefined => {
    const denied = fields.filter(
      (field) => (!partial || body[field] !== undefined) && !allows(`policy:${verb}:${field}`, id),
    );
    return denied.length === 0 ? undefined : fieldsDenied(denied);
  };

  // Writes body to the policy id with write, unless the body is invalid, the policy isn't there or
  // actor may not set its fields.
  const update = async (
    id: string,
    request: Request,
    partial: boolean,
    write: (id: string, body: Record<string, unknown>) => StoreResult<PolicyResponse>,
  ) => {
    const body = await readBody(request);
    if (!body.ok) {
      return problemResponse(body.problem);
    }
    const problem =
      policies.check(body.value, partial) ??
      checkPolicy(id) ??
      deniedFields(body.value, partial, "update", id);
    return problem === undefined ? policyResponse(write(id, body.value)) : problemResponse(problem);
  };

  return [
    http.get(collectionPath, ({ request }) => {
      const url = new URL(request.url);
      const page = parsePage(url);
      if (!page.ok) {
        return problemResponse(page.problem);
      }
      const { data, pagination } = policies.list(
        page.value,
        (policy) => allows("policy:read", policy.id),
        url.searchParams.get("name") ?? undefined,
      );
      return HttpResponse.json({ data: data.map(withActions), pagination });
    }),

    http.post(collectionPath, async ({ request }) => {
      const body = await readBody(request);
      if (!body.ok) {
        return problemResponse(body.problem);
      }
      const problem =
        policies.check(body.value, false) ?? deniedFields(body.value, false, "create");
      if (problem !== undefined) {
        return problemResponse(problem);
      }
      const result = policies.create(body.value);
      if (!result.ok) {
        return problemResponse(result.problem);
      }
      const location = `${new URL(request.url).pathname}/${result.value.id}`;
      return HttpResponse.json(
        { data: withActions(result.value) },
        { status: 201, headers: { Location: location } },
      );
    }),

    http.get<{ id: string }>(resourcePath, ({ params }) => {
      const missing = checkPolicy(params.id);
      return missing === undefined
        ? policyResponse(policies.get(params.id))
        : problemResponse(missing);
    }),

    http.put<{ id: string }>(resourcePath, ({ params, request }) =>
      update(params.id, request, false, policies.replace),
    ),

    http.patch<{ id: string }>(resourcePath, ({ params, request }) =>
      update(params.id, request, true, policies.patch),
    ),

    http.delete<{ id: string }>(resourcePath, ({ params }) => {
      const problem = checkPolicy(params.id, "policy:delete");
      if (problem !== undefined) {
        return problemResponse(problem);
      }
      const result = policies.remove(params.id);
      return result.ok ? new HttpResponse(null, { status: 204 }) : problemResponse(result.problem);
    }),
  ];
}
