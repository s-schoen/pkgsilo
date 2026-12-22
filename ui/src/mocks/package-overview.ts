import type { PackageOverviewResponse } from "@/api/gen/client/model/packageOverviewResponse.ts";
import type { PackageRecord } from "@/mocks/packages-data.ts";

// The most packages that the overview lists as the latest.
const maxLatest = 10;

// The package overview of the repositories with these IDs at the time now, as the API computes it
// (feature/package/service/overview.go), over packages, which the actor may read. Every persona may
// read every field, so no member is ever absent.
export function packageOverviewOf(
  repositoryIds: ReadonlyArray<string>,
  packages: ReadonlyArray<PackageRecord>,
  now: Date,
): PackageOverviewResponse {
  const readable = packages.filter(({ repositoryId }) => repositoryIds.includes(repositoryId));

  const first = dayOf(new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth() - 11, 1)));
  const today = dayOf(now);
  const uploads = new Map<string, number>();
  for (const { createdAt } of readable) {
    const date = dayOf(new Date(createdAt));
    if (date >= first && date <= today) {
      uploads.set(date, (uploads.get(date) ?? 0) + 1);
    }
  }

  return {
    repositories: repositoryIds.map((repositoryId) => {
      const own = readable.filter((pkg) => pkg.repositoryId === repositoryId);
      return {
        repositoryId,
        packages: own.length,
        size: own.reduce((sum, { size }) => sum + size, 0),
        unpublished: own.filter(({ distributions }) => distributions.length === 0).length,
      };
    }),
    uploads: [...uploads]
      .map(([date, count]) => ({ date, packages: count }))
      .toSorted((a, b) => a.date.localeCompare(b.date)),
    latest: readable
      .toSorted(
        (a, b) => Date.parse(b.createdAt) - Date.parse(a.createdAt) || a.id.localeCompare(b.id),
      )
      .slice(0, maxLatest)
      .map(({ id, repositoryId, name, version, architecture, createdBy, createdAt }) => ({
        id,
        repositoryId,
        name,
        version,
        architecture,
        createdBy,
        createdAt,
      })),
  };
}

// The UTC day of a time, as YYYY-MM-DD.
function dayOf(time: Date): string {
  return time.toISOString().slice(0, 10);
}
