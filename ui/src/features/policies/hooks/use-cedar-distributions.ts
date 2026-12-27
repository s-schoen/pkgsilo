import { useDbClient } from "@tanstack/react-db";
import { useCallback } from "react";

import { repositoriesCollection } from "@/features/repositories/api/repositories-collection.ts";
import {
  distributionKey,
  repositoryDistributionsCollection,
} from "@/features/repositories/api/repository-distributions-collection.ts";
import { useRepositoryPermissions } from "@/features/repositories/hooks/use-repository-permissions.ts";
import { loadCollection } from "@/lib/load-collection.ts";

import type { LoadCedarDistributions } from "@/features/policies/components/cedar-objects-data.ts";

// The function that loads the distributions of a repository that a policy names, only where the signed-in
// identity may read them. It stays the same while the permissions do.
export function useCedarDistributions(): LoadCedarDistributions {
  const client = useDbClient();
  const { canList, of } = useRepositoryPermissions();

  return useCallback(
    async (repositoryId) => {
      if (!canList) {
        return undefined;
      }
      try {
        const repositories = client.collection(repositoriesCollection);
        await loadCollection(repositories);
        const repository = repositories.get(repositoryId);
        if (repository === undefined || !of(repository).canReadDistributions) {
          return undefined;
        }
        const distributions = client.collection(repositoryDistributionsCollection(repositoryId));
        await loadCollection(distributions);
        return distributions.toArray.map(distributionKey);
      } catch {
        // The editor can do without them.
        return undefined;
      }
    },
    [client, canList, of],
  );
}
