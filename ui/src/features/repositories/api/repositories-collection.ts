import {
  DeleteOperationItemNotFoundError,
  queryCollectionOptions,
} from "@tanstack/query-db-collection";
import { collectionOptions } from "@tanstack/react-db";

import {
  createRepository,
  deleteRepository,
  getListRepositoriesQueryKey,
  listRepositories,
  patchRepository,
} from "@/api/gen/client/repositories/repositories.ts";
import { untagged } from "@/api/query-key.ts";
import { isRepositoryNotFound } from "@/features/repositories/utils/api-problem.ts";

import type { RepositoryResponse } from "@/api/gen/client/model/repositoryResponse.ts";
import type { QueryClient } from "@tanstack/react-query";

// The metadata of an insert into repositoriesCollection, which learns the API's repository: the
// optimistic row has an id of the client's, and onCreated gets the created repository with its
// own, as a create page needs to show it.
export type InsertRepositoryMetadata = {
  onCreated: (repository: RepositoryResponse) => void;
};

function isInsertRepositoryMetadata(metadata: unknown): metadata is InsertRepositoryMetadata {
  return (
    typeof metadata === "object" &&
    metadata !== null &&
    "onCreated" in metadata &&
    typeof metadata.onCreated === "function"
  );
}

// The most repositories that a page of the API's list holds.
const pageSize = 100;

// Every repository that the actor may read, with the fields it may read: the others are absent, as
// the API leaves them out. The pages' loaders preload it; the pages read it with useLiveQuery and
// change it through useDbClient().collection(repositoriesCollection). A change shows at once and is
// sent to the API; once the API answers, its answer replaces the change, and if it fails, the
// change rolls back and the caller's transaction rejects with the API's error.
export const repositoriesCollection = collectionOptions("repositories", (client) => {
  const queryClient = client.requireDependency<QueryClient>("queryClient");

  return queryCollectionOptions({
    id: "repositories",
    queryClient,
    queryKey: untagged(getListRepositoriesQueryKey()),
    // Every page, since the collection's queries see only what it has loaded.
    queryFn: async ({ signal }) => {
      const repositories: Array<RepositoryResponse> = [];
      let offset: number | null = 0;
      while (offset !== null) {
        const page = await listRepositories({ offset, limit: pageSize }, { signal });
        repositories.push(...page.data.data);
        offset = page.data.pagination.nextOffset;
      }
      return repositories;
    },
    getKey: (repository) => repository.id,
    onInsert: async ({ transaction, collection }) => {
      const created = await Promise.all(
        transaction.mutations.map(async ({ modified }) => {
          if (modified.name === undefined || modified.format === undefined) {
            throw new Error("a new repository needs its name and format");
          }
          // An empty description is none: the request leaves it out, so that an actor who may not
          // set it can create a repository without one.
          const response = await createRepository({
            name: modified.name,
            format: modified.format,
            description: modified.description === "" ? undefined : modified.description,
            // Absent for an unsigned repository, so that an actor who may not set it can create one.
            signingKeyId: modified.signingKeyId ?? undefined,
          });
          return response.data.data;
        }),
      );
      // The optimistic row has an id of the client's: the API's row, with its own id, replaces it.
      await collection.utils.writeUpsert(created);
      transaction.mutations.forEach(({ metadata }, index) => {
        // Promise.all keeps the order: the created repository of each mutation is at its index.
        if (isInsertRepositoryMetadata(metadata)) {
          metadata.onCreated(created[index]);
        }
      });
    },
    // Patches only the fields that changed, so that a field the actor may not write, or another
    // user changed meanwhile, stays as it is. Only the description and the signing key can change; a
    // null signing key is a change too: it unlinks the key.
    onUpdate: async ({ transaction, collection }) => {
      const updated = await Promise.all(
        transaction.mutations.map(async ({ key, changes }) => {
          const response = await patchRepository(String(key), {
            description: changes.description,
            signingKeyId: changes.signingKeyId,
          });
          return response.data.data;
        }),
      );
      await collection.utils.writeUpsert(updated);
    },
    onDelete: async ({ transaction, collection }) => {
      const keys = transaction.mutations.map(({ key }) => String(key));
      await Promise.all(
        keys.map(async (id) => {
          try {
            await deleteRepository(id);
          } catch (error) {
            // Deleted already, or hidden from the actor since: either way, it leaves the list.
            if (!isRepositoryNotFound(error)) {
              throw error;
            }
          }
        }),
      );
      await Promise.all(
        keys.map(async (id) => {
          try {
            await collection.utils.writeDelete(id);
          } catch (error) {
            // A refetch removed it first.
            if (!(error instanceof DeleteOperationItemNotFoundError)) {
              throw error;
            }
          }
        }),
      );
    },
  });
});
