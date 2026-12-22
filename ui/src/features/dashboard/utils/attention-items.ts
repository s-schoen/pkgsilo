import { isExpired, signingKeyName } from "@/features/signing-keys/utils/signing-key-format.ts";

import type { PackageOverviewResponseRepositoriesItem } from "@/api/gen/client/model/packageOverviewResponseRepositoriesItem.ts";
import type { RepositoryResponse } from "@/api/gen/client/model/repositoryResponse.ts";
import type { SigningKeyResponse } from "@/api/gen/client/model/signingKeyResponse.ts";

// A repository that an item names; one whose name the actor may not read has its id as its name.
export type AttentionRepository = { id: string; name: string };

// Something on the dashboard that needs attention, with the repositories it's about, by name:
// - the signing keys that failed to load, any of which may have expired;
// - a signing key that has expired, or that expires soon, and the repositories that it signs;
// - the unsigned repositories that contain packages;
// - the packages in no distribution, count in all, and how many each repository holds.
export type AttentionItem =
  | { kind: "missingKeys" }
  | {
      kind: "expiredKey" | "expiringKey";
      key: { id: string; name: string };
      expiresAt: string;
      repositories: Array<AttentionRepository>;
    }
  | { kind: "unsignedRepositories"; repositories: Array<AttentionRepository> }
  | {
      kind: "unpublishedPackages";
      count: number;
      repositories: Array<AttentionRepository & { count: number }>;
    };

type AttentionData = {
  // The repositories and the signing keys that the actor may read, the keys undefined if they failed
  // to load.
  repositories: ReadonlyArray<RepositoryResponse>;
  signingKeys: ReadonlyArray<SigningKeyResponse> | undefined;
  // The package numbers per repository, undefined if the actor may read no packages, or if they
  // failed to load.
  overview: ReadonlyArray<PackageOverviewResponseRepositoriesItem> | undefined;
  now: Date;
};

// How long before its expiry a key needs attention: 30 days, in milliseconds.
const expiryNotice = 30 * 24 * 60 * 60 * 1000;

function byName(a: { name: string }, b: { name: string }): number {
  return a.name.localeCompare(b.name);
}

// What needs attention, the most urgent first: the expired keys, the keys that expire within 30
// days, each of them by expiry, then the unsigned repositories and the unpublished packages. A key
// counts only if a repository links it, and so do the keys that failed to load, whose item takes the
// place of theirs. A field that the actor may not read says nothing: neither a hidden expiry nor a
// hidden signingKeyId is an item, and a hidden unpublished counts as none.
export function attentionItems({
  repositories,
  signingKeys,
  overview = [],
  now,
}: AttentionData): Array<AttentionItem> {
  const named = repositories
    .map(({ id, name = id, signingKeyId }) => ({ id, name, signingKeyId }))
    .toSorted(byName);
  const numbers = new Map(overview.map((entry) => [entry.repositoryId, entry]));

  const keys = (signingKeys ?? [])
    .flatMap((key) => {
      const { expiresAt } = key;
      const linking = named.filter(({ signingKeyId }) => signingKeyId === key.id);
      if (expiresAt === undefined || expiresAt === null || linking.length === 0) {
        return [];
      }
      if (Date.parse(expiresAt) - now.getTime() > expiryNotice) {
        return [];
      }
      return [
        {
          kind: isExpired(expiresAt, now.getTime())
            ? ("expiredKey" as const)
            : ("expiringKey" as const),
          key: { id: key.id, name: signingKeyName(key) },
          expiresAt,
          repositories: linking.map(({ id, name }) => ({ id, name })),
        },
      ];
    })
    // An expired key's expiry is before every other's, so the expired ones come first.
    .toSorted((a, b) => Date.parse(a.expiresAt) - Date.parse(b.expiresAt) || byName(a.key, b.key));

  const items: Array<AttentionItem> = [...keys];
  if (
    signingKeys === undefined &&
    named.some(({ signingKeyId }) => typeof signingKeyId === "string")
  ) {
    items.push({ kind: "missingKeys" });
  }
  const unsigned = named
    .filter(({ id, signingKeyId }) => signingKeyId === null && (numbers.get(id)?.packages ?? 0) > 0)
    .map(({ id, name }) => ({ id, name }));
  if (unsigned.length > 0) {
    items.push({ kind: "unsignedRepositories", repositories: unsigned });
  }
  const unpublished = named
    .map(({ id, name }) => ({ id, name, count: numbers.get(id)?.unpublished ?? 0 }))
    .filter(({ count }) => count > 0);
  if (unpublished.length > 0) {
    items.push({
      kind: "unpublishedPackages",
      count: unpublished.reduce((sum, { count }) => sum + count, 0),
      repositories: unpublished,
    });
  }
  return items;
}
