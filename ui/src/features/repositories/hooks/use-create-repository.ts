import { useDbClient } from "@tanstack/react-db";
import { useCallback } from "react";

import { showToast } from "@/components/ui/toast";
import { apiProblem } from "@/features/identities/utils/api-problem.ts";
import { repositoriesCollection } from "@/features/repositories/api/repositories-collection.ts";
import { isRepositoryNameTaken } from "@/features/repositories/utils/api-problem.ts";
import {
  isSigningKeyExpired,
  isSigningKeyNotFound,
} from "@/features/signing-keys/utils/signing-key-problem.ts";
import { m } from "@/paraglide/messages.js";

import type { CreateRepositoryRequest } from "@/api/gen/client/model/createRepositoryRequest.ts";
import type { RepositoryResponse } from "@/api/gen/client/model/repositoryResponse.ts";
import type { InsertRepositoryMetadata } from "@/features/repositories/api/repositories-collection.ts";

// The outcome of a create: the created repository, with the API's id and perhaps nothing else, as
// an actor who may create but not read a repository gets only its id; a taken name, or a signing
// key that the API can't find for the actor or that has expired, for the form to show on its
// field; or another failure, which a toast has shown already.
export type CreateRepositoryResult =
  | { status: "created"; repository: RepositoryResponse }
  | { status: "name-taken" }
  | { status: "signing-key-not-found" }
  | { status: "signing-key-expired" }
  | { status: "failed" };

// Creates a repository, for the create page: it inserts it into repositoriesCollection, which sends
// it to the API, and resolves once the API has answered. A failure other than a taken name or a
// rejected signing key, a denied one (403) too, as of a key that the actor may not use, shows a
// toast.
export function useCreateRepository() {
  const collection = useDbClient().collection(repositoriesCollection);

  return useCallback(
    async (request: CreateRepositoryRequest): Promise<CreateRepositoryResult> => {
      let created: RepositoryResponse | undefined;
      const metadata: InsertRepositoryMetadata = {
        onCreated: (repository) => {
          created = repository;
        },
      };
      try {
        // The API gives the repository its id, which replaces this one once it has answered.
        await collection
          .insert(
            {
              id: crypto.randomUUID(),
              name: request.name,
              format: request.format,
              description: request.description ?? "",
              signingKeyId: request.signingKeyId ?? null,
            },
            { metadata },
          )
          .when("settled");
      } catch (error) {
        if (isRepositoryNameTaken(error)) {
          return { status: "name-taken" };
        }
        if (isSigningKeyNotFound(error)) {
          return { status: "signing-key-not-found" };
        }
        if (isSigningKeyExpired(error)) {
          return { status: "signing-key-expired" };
        }
        showToast({
          title:
            apiProblem(error).status === 403
              ? m.repositoryCreateForbidden()
              : m.repositoryCreateFailed(),
          variant: "danger",
        });
        return { status: "failed" };
      }
      if (created === undefined) {
        throw new Error("the repositories collection didn't report the created repository");
      }
      return { status: "created", repository: created };
    },
    [collection],
  );
}
