import { useQueryClient } from "@tanstack/react-query";
import { useCallback } from "react";

import {
  getListRepositoryDistributionsQueryKey,
  usePatchRepositoryDistribution,
} from "@/api/gen/client/repositories/repositories.ts";
import { showToast } from "@/components/ui/toast";
import { apiProblem } from "@/features/identities/utils/api-problem.ts";
import { repositoryDistributionQueryOptions } from "@/features/repositories/api/repository-distribution-query.ts";
import { m } from "@/paraglide/messages.js";

// Changes how many versions of each package the distribution name of the repository repositoryId
// keeps, 0 for all (PATCH /repositories/{id}/distributions/{name}), for the dialog that changes it:
// save resolves once the API has answered, with whether it saved the limit, and isPending tells
// whether a save runs. Once saved, a toast says so, the distribution's page shows the API's answer
// (repositoryDistributionQueryOptions), and the repository's distributions
// (repositoryDistributionsCollection, whose query key is the list's) load again where they show, or
// once they do. A failure shows a toast. A denied change (403) also refreshes the permissions, the
// distributions and the repositories with their actions (invalidateOnForbidden); a 401 shows no
// toast, since it leads to the sign-in page (redirectOnUnauthorized).
export function useSaveMaxVersions(repositoryId: string, name: string) {
  const queryClient = useQueryClient();
  const { mutateAsync, isPending } = usePatchRepositoryDistribution();

  const save = useCallback(
    async (maxVersions: number): Promise<boolean> => {
      const { queryKey } = repositoryDistributionQueryOptions(repositoryId, name);
      let response;
      try {
        response = await mutateAsync({ id: repositoryId, name, data: { maxVersions } });
      } catch (error) {
        const { status } = apiProblem(error);
        if (status !== 401) {
          showToast({
            title: status === 403 ? m.repositorySaveForbidden() : m.repositorySaveFailed(),
            variant: "danger",
          });
        }
        return false;
      }
      // A read that started before the change would show the old limit again.
      await queryClient.cancelQueries({ queryKey });
      queryClient.setQueryData(queryKey, response);
      void queryClient.invalidateQueries({
        queryKey: getListRepositoryDistributionsQueryKey(repositoryId),
      });
      showToast({
        title:
          maxVersions === 0
            ? m.repositoryDistributionMaxVersionsRemoved({ name })
            : m.repositoryDistributionMaxVersionsChanged({ name, count: maxVersions }),
        variant: "success",
      });
      return true;
    },
    [repositoryId, name, mutateAsync, queryClient],
  );
  return { save, isPending };
}
