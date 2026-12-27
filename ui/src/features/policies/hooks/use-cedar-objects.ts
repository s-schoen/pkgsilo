import { useLiveQuery } from "@tanstack/react-db";
import { useMemo } from "react";

import { groupsCollection } from "@/features/groups/api/groups-collection.ts";
import { useGroupPermissions } from "@/features/groups/hooks/use-group-permissions.ts";
import { identitiesCollection } from "@/features/identities/api/identities-collection.ts";
import { useIdentityPermissions } from "@/features/identities/hooks/use-identity-permissions.ts";
import { policiesCollection } from "@/features/policies/api/policies-collection.ts";
import { usePolicyPermissions } from "@/features/policies/hooks/use-policy-permissions.ts";
import { repositoriesCollection } from "@/features/repositories/api/repositories-collection.ts";
import { useRepositoryPermissions } from "@/features/repositories/hooks/use-repository-permissions.ts";
import { signingKeysCollection } from "@/features/signing-keys/api/signing-keys-collection.ts";
import { useSigningKeyPermissions } from "@/features/signing-keys/hooks/use-signing-key-permissions.ts";

import type { IdentityResponse } from "@/api/gen/client/model/identityResponse.ts";
import type { CedarObject, CedarObjects } from "@/features/policies/utils/cedar-objects.ts";

// The objects that a policy can name, by type, as they are now: a renamed one has its new name. The lists
// load in the background, only those that the signed-in identity may read, and only of the given entity
// types, or of every type. A list that hasn't loaded, or failed to, is missing.
export function useCedarObjects(types: ReadonlySet<string> | "all"): CedarObjects {
  const isWanted = (type: string) => types === "all" || types.has(type);
  const listsIdentities = useIdentityPermissions().canList && isWanted("Identity");
  const listsGroups = useGroupPermissions().canList && isWanted("Group");
  const listsRepositories = useRepositoryPermissions().canList && isWanted("Repository");
  const listsSigningKeys = useSigningKeyPermissions().canList && isWanted("SigningKey");
  const listsPolicies = usePolicyPermissions().canList && isWanted("Policy");

  const identities = useObjects(
    useLiveQuery((q) => (listsIdentities ? q.from({ row: identitiesCollection }) : undefined)),
    identityObject,
  );
  const groups = useObjects(
    useLiveQuery((q) => (listsGroups ? q.from({ row: groupsCollection }) : undefined)),
    namedObject,
  );
  const repositories = useObjects(
    useLiveQuery((q) => (listsRepositories ? q.from({ row: repositoriesCollection }) : undefined)),
    namedObject,
  );
  const signingKeys = useObjects(
    useLiveQuery((q) => (listsSigningKeys ? q.from({ row: signingKeysCollection }) : undefined)),
    namedObject,
  );
  const policies = useObjects(
    useLiveQuery((q) => (listsPolicies ? q.from({ row: policiesCollection }) : undefined)),
    namedObject,
  );

  return useMemo(() => {
    const lists = [
      ["Identity", identities],
      ["Group", groups],
      ["Repository", repositories],
      ["SigningKey", signingKeys],
      ["Policy", policies],
    ] as const;
    return new Map(lists.flatMap(([type, list]) => (list === undefined ? [] : [[type, list]])));
  }, [identities, groups, repositories, signingKeys, policies]);
}

// The rows of a live query as objects by id, or undefined unless they have loaded.
function useObjects<Row>(
  { data, isReady }: { data: ReadonlyArray<Row> | undefined; isReady: boolean },
  toObject: (row: Row) => CedarObject,
): ReadonlyMap<string, CedarObject> | undefined {
  return useMemo(() => {
    if (data === undefined || !isReady) {
      return undefined;
    }
    return new Map(data.map(toObject).map((object) => [object.id, object]));
  }, [data, isReady, toObject]);
}

function identityObject({ id, displayName, username }: IdentityResponse): CedarObject {
  return { id, name: displayName, username };
}

function namedObject({ id, name }: { id: string; name?: string }): CedarObject {
  return { id, name };
}
