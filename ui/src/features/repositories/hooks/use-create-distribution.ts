import { useQueryClient } from "@tanstack/react-query";
import { useCallback } from "react";

import {
  getListRepositoryDistributionsQueryKey,
  useCreateRepositoryDistribution,
} from "@/api/gen/client/repositories/repositories.ts";
import { showToast } from "@/components/ui/toast";
import { apiProblem } from "@/features/identities/utils/api-problem.ts";
import { isDistributionNameTaken } from "@/features/repositories/utils/api-problem.ts";
import { m } from "@/paraglide/messages.js";

// The outcome of a create: created, which a toast has said; a name that another distribution of the
// repository has, for the form to show on its field; or another failure, which a toast has shown
// already.
export type CreateDistributionResult =
  | { status: "created" }
  | { status: "name-taken" }
  | { status: "failed" };

// Creates a distribution in the repository repositoryId (POST /repositories/{id}/distributions), for
// the create distribution dialog, with its limit of versions, 0 for none: create resolves once the API has answered, and isPending tells
// whether a create runs. Once created, a toast says so, and the repository's distributions
// (repositoryDistributionsCollection, whose query key is the list's) load again where they show. A
// denied create (403) shows a toast, and refreshes the permissions, the distributions and the
// repositories with their actions (invalidateOnForbidden); a 401 shows none, since it leads to the
// sign-in page (redirectOnUnauthorized); any other failure but a taken name shows a toast too.
export function useCreateDistribution(repositoryId: string) {
  const queryClient = useQueryClient();
  const { mutateAsync, isPending } = useCreateRepositoryDistribution();

  const create = useCallback(
    async (name: string, maxVersions: number): Promise<CreateDistributionResult> => {
      try {
        await mutateAsync({ id: repositoryId, data: { name, maxVersions } });
      } catch (error) {
        if (isDistributionNameTaken(error)) {
          return { status: "name-taken" };
        }
        const { status } = apiProblem(error);
        if (status !== 401) {
          showToast({
            title:
              status === 403
                ? m.repositoryDistributionCreateForbidden()
                : m.repositoryDistributionCreateFailed(),
            variant: "danger",
          });
        }
        return { status: "failed" };
      }
      void queryClient.invalidateQueries({
        queryKey: getListRepositoryDistributionsQueryKey(repositoryId),
      });
      showToast({ title: m.repositoryDistributionCreated({ name }), variant: "success" });
      return { status: "created" };
    },
    [repositoryId, mutateAsync, queryClient],
  );
  return { create, isPending };
}
