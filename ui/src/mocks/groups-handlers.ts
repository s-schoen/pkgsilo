import { http, HttpResponse } from "msw";

import { groupNotFound, memberNotFound } from "@/mocks/groups-store.ts";
import { groupActions, isAllowed } from "@/mocks/personas.ts";
import {
  badRequest,
  fieldsDenied,
  forbiddenWith,
  identityNotFound,
  problemResponse,
} from "@/mocks/problems.ts";
import { pageOf, parsePage, readBody } from "@/mocks/requests.ts";

import type { GroupResponse } from "@/api/gen/client/model/groupResponse.ts";
import type { Problem } from "@/api/gen/client/model/problem.ts";
import type { GroupsStore } from "@/mocks/groups-store.ts";
import type { IdentitiesStore } from "@/mocks/identities-store.ts";
import type { Actor } from "@/mocks/personas.ts";
import type { StoreResult } from "@/mocks/problems.ts";

const collectionPath = "*/api/v1/groups";
const resourcePath = `${collectionPath}/:id`;
const membersPath = `${resourcePath}/members`;
const memberPath = `${membersPath}/:identityId`;

const forbidden = forbiddenWith("The policies do not allow this action on the group.");

const uuidPattern = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

// The 400 of a member parameter that is neither a UUID nor me (core/request).
const invalidMember: Problem = {
  type: "https://pkgsilo/problems/invalid-query",
  title: "Invalid query parameters",
  status: 400,
  detail: "The request contains invalid query parameters.",
  errors: [{ parameter: "member", detail: 'must be a UUID or "me"' }],
};

// The 400 of a body where the API takes none, as adding a member.
const bodyNotEmpty: Problem = { ...badRequest, detail: "The request body must be empty." };

// The handlers of the group and group member endpoints over groups, for the mock API of
// `task ui:dev:mock`, as actor: every group carries the actions that actor may do to it
// (allowedActions), a group that actor may not read answers like a missing one, a write that it
// may not do 403, a write of a name that it may not set fields-denied. The members are identities
// of identities, which every persona may read. They check in the API's order: the body, the
// group, the action, then the identity.
export function createGroupsHandlers(
  groups: GroupsStore,
  identities: IdentitiesStore,
  actor: () => Actor,
) {
  const allows = (action: string, id: string) => isAllowed(actor(), action, id);
  const withActions = (group: GroupResponse): GroupResponse => ({
    ...group,
    allowedActions: groupActions(actor(), group.id),
  });
  // The API's answer to a result: the group in its envelope, or the problem.
  const groupResponse = (result: StoreResult<GroupResponse>) =>
    result.ok
      ? HttpResponse.json({ data: withActions(result.value) })
      : problemResponse(result.problem);

  // The problem of the group id, unless it exists, actor may read it and, if given, do action.
  const checkGroup = (id: string, action?: string): Problem | undefined => {
    const group = groups.get(id);
    if (!group.ok || !allows("group:read", id)) {
      return groupNotFound;
    }
    return action === undefined || allows(action, id) ? undefined : forbidden;
  };

  // Whether the identity with this id exists and actor may read it.
  const isReadableIdentity = (id: string) => identities.get(id).ok && allows("identity:read", id);

  // Writes body's name to the group id with write, unless the body is invalid, the group isn't
  // there or actor may not set the name. A replace sets the name even if its body lacks it.
  const update = async (
    id: string,
    request: Request,
    partial: boolean,
    write: (id: string, body: Record<string, unknown>) => StoreResult<GroupResponse>,
  ) => {
    const body = await readBody(request);
    if (!body.ok) {
      return problemResponse(body.problem);
    }
    const invalid = groups.check(body.value, partial);
    if (invalid !== undefined) {
      return problemResponse(invalid);
    }
    const missing = checkGroup(id);
    if (missing !== undefined) {
      return problemResponse(missing);
    }
    const setsName = !partial || body.value.name !== undefined;
    if (setsName && !allows("group:update:name", id)) {
      return problemResponse(fieldsDenied(["name"]));
    }
    return groupResponse(write(id, body.value));
  };

  return [
    http.get(collectionPath, ({ request }) => {
      const url = new URL(request.url);
      const page = parsePage(url);
      if (!page.ok) {
        return problemResponse(page.problem);
      }
      const member = url.searchParams.get("member");
      if (member !== null && member !== "me" && !uuidPattern.test(member)) {
        return problemResponse(invalidMember);
      }
      let memberId: string | undefined;
      if (member !== null) {
        memberId = member === "me" ? actor().id : member.toLowerCase();
      }
      // A filter, not a path: an identity that actor may not read is a member of none, and a
      // group stays only when actor may read its members too, so that the filter tells no more
      // than the group's page.
      const visible = (group: GroupResponse) =>
        allows("group:read", group.id) &&
        (memberId === undefined || allows("group:readMembers", group.id));
      // Every persona may read the names of the groups that it may read.
      const name = url.searchParams.get("name") ?? undefined;
      const { data, pagination } =
        memberId !== undefined && !isReadableIdentity(memberId)
          ? pageOf([], page.value)
          : groups.list(page.value, { name, member: memberId, visible });
      return HttpResponse.json({ data: data.map(withActions), pagination });
    }),

    http.post(collectionPath, async ({ request }) => {
      const body = await readBody(request);
      if (!body.ok) {
        return problemResponse(body.problem);
      }
      const invalid = groups.check(body.value, false);
      if (invalid !== undefined) {
        return problemResponse(invalid);
      }
      if (!isAllowed(actor(), "group:create:name")) {
        return problemResponse(fieldsDenied(["name"]));
      }
      const result = groups.create(body.value);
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
      const missing = checkGroup(params.id);
      return missing === undefined
        ? groupResponse(groups.get(params.id))
        : problemResponse(missing);
    }),

    http.put<{ id: string }>(resourcePath, ({ params, request }) =>
      update(params.id, request, false, groups.replace),
    ),

    http.patch<{ id: string }>(resourcePath, ({ params, request }) =>
      update(params.id, request, true, groups.patch),
    ),

    http.delete<{ id: string }>(resourcePath, ({ params }) => {
      const problem = checkGroup(params.id, "group:delete") ?? problemOf(groups.remove(params.id));
      return problem === undefined
        ? new HttpResponse(null, { status: 204 })
        : problemResponse(problem);
    }),

    http.get<{ id: string }>(membersPath, ({ params, request }) => {
      const page = parsePage(new URL(request.url));
      if (!page.ok) {
        return problemResponse(page.problem);
      }
      const problem = checkGroup(params.id, "group:readMembers");
      if (problem !== undefined) {
        return problemResponse(problem);
      }
      const members = groups.listMembers(params.id, page.value);
      return members.ok ? HttpResponse.json(members.value) : problemResponse(members.problem);
    }),

    http.put<{ id: string; identityId: string }>(memberPath, async ({ params, request }) => {
      if ((await request.text()) !== "") {
        return problemResponse(bodyNotEmpty);
      }
      const problem =
        checkGroup(params.id, "group:addMember") ??
        (isReadableIdentity(params.identityId) ? undefined : identityNotFound) ??
        problemOf(groups.addMember(params.id, params.identityId));
      return problem === undefined
        ? new HttpResponse(null, { status: 204 })
        : problemResponse(problem);
    }),

    http.delete<{ id: string; identityId: string }>(memberPath, ({ params }) => {
      const problem =
        checkGroup(params.id, "group:removeMember") ??
        (isReadableIdentity(params.identityId) ? undefined : memberNotFound) ??
        problemOf(groups.removeMember(params.id, params.identityId));
      return problem === undefined
        ? new HttpResponse(null, { status: 204 })
        : problemResponse(problem);
    }),
  ];
}

// The problem of a result, if it failed.
function problemOf(result: StoreResult<unknown>): Problem | undefined {
  return result.ok ? undefined : result.problem;
}
