import type { PackageOverviewResponseRepositoriesItem } from "@/api/gen/client/model/packageOverviewResponseRepositoriesItem.ts";
import type { RepositoryResponse } from "@/api/gen/client/model/repositoryResponse.ts";

// What a repository is ranked by: its number of packages, or the size of their files in bytes.
export type RepositoryMeasure = "packages" | "size";

// How many repositories the ranking names.
const maxRepositories = 10;

// The largest repositories by the measure, largest first, and the sum of the rest, which is
// undefined if there is no rest. Repositories of the same value are ordered by name. A repository
// whose name the actor may not read has its id as its name. Those without packages are left out, as
// are those whose size the actor may not read when they're ranked by size.
export function rankRepositories(
  overview: ReadonlyArray<PackageOverviewResponseRepositoriesItem>,
  repositories: ReadonlyArray<RepositoryResponse>,
  measure: RepositoryMeasure,
) {
  const names = new Map(repositories.map(({ id, name }) => [id, name]));
  const ranking = overview
    .flatMap((entry) => {
      const value = entry[measure];
      return entry.packages === 0 || value === undefined
        ? []
        : [
            {
              id: entry.repositoryId,
              name: names.get(entry.repositoryId) ?? entry.repositoryId,
              value,
            },
          ];
    })
    .toSorted((a, b) => b.value - a.value || a.name.localeCompare(b.name));
  const rest = ranking.slice(maxRepositories);
  return {
    largest: ranking.slice(0, maxRepositories),
    other: rest.length === 0 ? undefined : rest.reduce((sum, { value }) => sum + value, 0),
  };
}
