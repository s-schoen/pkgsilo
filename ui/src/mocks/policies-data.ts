import { fixedGroupIds } from "@/mocks/groups-data.ts";
import { adminId, idOf, pkgsiloId } from "@/mocks/identities-data.ts";
import { fixedRepositories } from "@/mocks/repositories-data.ts";
import { fixedSigningKeys } from "@/mocks/signing-keys-data.ts";

import type { PolicyResponse } from "@/api/gen/client/model/policyResponse.ts";

const [{ id: internalId }] = fixedRepositories;
const [{ id: releasesKeyId }] = fixedSigningKeys;

// The policies that the mock API starts with, on every page load: those that the
// migrations seed (migrations/), then administrators, which `pkgsilo identity create --admin`
// creates (app/administrators.go), and others by the admin or by people among the fixed identities, some edited
// since, one with a forbid and two with several statements. They're in the order the API lists
// them: by creation, then by id.
export const fixedPolicies: ReadonlyArray<PolicyResponse> = [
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
    id: "00000000-0000-4000-8000-000000000308",
    name: "manage-own-sessions",
    source: `permit (
    principal,
    action in [Action::"session:read", Action::"session:readFields", Action::"session:delete"],
    resource is Session
) when { resource.owner == principal };`,
    createdBy: pkgsiloId,
    updatedBy: pkgsiloId,
    createdAt: "2026-01-05T09:00:00Z",
    updatedAt: "2026-01-05T09:00:00Z",
  },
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
  {
    id: "00000000-0000-4000-8000-000000000309",
    name: "ci publishes internal packages",
    source: `permit (
    principal == Identity::"${idOf("ci-bot")}",
    action in [Action::"package:create", Action::"package:publish"],
    resource in Repository::"${internalId}"
);

permit (
    principal in Group::"${fixedGroupIds.ci}",
    action == Action::"signingkey:use",
    resource == SigningKey::"${releasesKeyId}"
);`,
    createdBy: adminId,
    updatedBy: adminId,
    createdAt: "2026-10-12T07:45:00Z",
    updatedAt: "2026-10-12T07:45:00Z",
  },
];
