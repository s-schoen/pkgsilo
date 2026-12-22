import { RepositoryResponseFormat } from "@/api/gen/client/model/repositoryResponseFormat.ts";

import type { PackageOverviewResponseRepositoriesItem } from "@/api/gen/client/model/packageOverviewResponseRepositoriesItem.ts";
import type { RepositoryResponse } from "@/api/gen/client/model/repositoryResponse.ts";

// The number of repositories of each format, without the formats that none has. A repository whose
// format the actor may not read counts for none, so the list is empty if every format is hidden.
export function repositoryFormats(repositories: ReadonlyArray<RepositoryResponse>) {
  return Object.values(RepositoryResponseFormat)
    .map((format) => ({
      format,
      count: repositories.filter((repository) => repository.format === format).length,
    }))
    .filter(({ count }) => count > 0);
}

// The packages of all repositories and the size of their files. The size is undefined if there are
// packages, but the actor may read the size of none: a repository without packages has the size 0
// even then, which says nothing about the others.
export function packageTotals(
  repositories: ReadonlyArray<PackageOverviewResponseRepositoriesItem>,
) {
  const packages = repositories.reduce((sum, repository) => sum + repository.packages, 0);
  const sizes = repositories
    .filter((repository) => repository.packages > 0)
    .flatMap(({ size }) => (size === undefined ? [] : [size]));
  const size =
    packages > 0 && sizes.length === 0 ? undefined : sizes.reduce((sum, value) => sum + value, 0);
  return { packages, size };
}
