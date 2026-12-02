import { fixedGroupIds } from "@/mocks/groups-data.ts";
import { adminId, fixedIdentities, pkgsiloId } from "@/mocks/identities-data.ts";

import type { PolicyResponse } from "@/api/gen/client/model/policyResponse.ts";

// The id of the fixed identity with this username.
function idOf(username: string): string {
  const identity = fixedIdentities.find((candidate) => candidate.username === username);
  if (identity === undefined) {
    throw new Error(`no fixed identity has the username ${username}`);
  }
  return identity.id;
}

// The policies that the mock API starts with, on every page load: those that pkgsilo seeds on its
// first start (app/bootstrap.go, migrations/), and others by the admin or by people among the fixed
// identities, some edited since, one with a forbid and one with several statements. They're in the
// order the API lists them: by creation.
export const fixedPolicies: ReadonlyArray<PolicyResponse> = [
  {
    id: "00000000-0000-4000-8000-000000000301",
    name: "administrators",
    source: `permit (principal in Group::"${fixedGroupIds.administrators}", action, resource);`,
    createdBy: pkgsiloId,
    updatedBy: pkgsiloId,
    createdAt: "2026-01-05T09:00:31Z",
    updatedAt: "2026-01-05T09:00:31Z",
  },
  {
    id: "00000000-0000-4000-8000-000000000302",
    name: "read-own-identity",
    source:
      'permit (principal, action in [Action::"identity:read", Action::"identity:readFields"], resource is Identity) when { resource == principal };',
    createdBy: pkgsiloId,
    updatedBy: pkgsiloId,
    createdAt: "2026-01-05T09:00:00Z",
    updatedAt: "2026-01-05T09:00:00Z",
  },
  {
    id: "00000000-0000-4000-8000-000000000303",
    name: "manage-own-api-keys",
    source: `permit (
    principal,
    action in [Action::"apikey:read", Action::"apikey:readFields", Action::"apikey:create", Action::"apikey:delete"],
    resource is APIKey
) when { resource.owner == principal };`,
    createdBy: pkgsiloId,
    updatedBy: pkgsiloId,
    createdAt: "2026-01-05T09:00:00Z",
    updatedAt: "2026-01-05T09:00:00Z",
  },
  {
    id: "00000000-0000-4000-8000-000000000304",
    name: "manage-own-password",
    source: `permit (
    principal,
    action in [Action::"password:read", Action::"password:readFields", Action::"password:change"],
    resource is Password
) when { resource.owner == principal };`,
    createdBy: pkgsiloId,
    updatedBy: pkgsiloId,
    createdAt: "2026-01-05T09:00:00Z",
    updatedAt: "2026-01-05T09:00:00Z",
  },
  {
    id: "00000000-0000-4000-8000-000000000305",
    name: "maintainers manage groups",
    source: `// Maintainers create groups and decide who's in them, but leave the administrators alone.
permit (
    principal in Group::"${fixedGroupIds.maintainers}",
    action in [
        Action::"read",
        Action::"group:create",
        Action::"group:update",
        Action::"group:addMember",
        Action::"group:removeMember"
    ],
    resource
);

forbid (
    principal,
    action in [Action::"group:addMember", Action::"group:removeMember", Action::"group:delete"],
    resource == Group::"${fixedGroupIds.administrators}"
) unless { principal in Group::"${fixedGroupIds.administrators}" };`,
    createdBy: adminId,
    updatedBy: idOf("grace.hopper"),
    createdAt: "2026-01-06T11:05:00Z",
    updatedAt: "2026-03-03T09:10:00Z",
  },
  {
    id: "00000000-0000-4000-8000-000000000306",
    name: "auditors read everything",
    source: `permit (principal in Group::"${fixedGroupIds.auditors}", action in Action::"read", resource);`,
    createdBy: adminId,
    updatedBy: adminId,
    createdAt: "2026-08-10T09:35:00Z",
    updatedAt: "2026-08-10T09:35:00Z",
  },
  {
    id: "00000000-0000-4000-8000-000000000307",
    name: "no deleting identities",
    source: `forbid (principal, action == Action::"identity:delete", resource)
unless { principal in Group::"${fixedGroupIds.administrators}" };`,
    createdBy: idOf("barbara.liskov"),
    updatedBy: adminId,
    createdAt: "2026-09-01T08:00:00Z",
    updatedAt: "2026-11-20T15:30:00Z",
  },
];
