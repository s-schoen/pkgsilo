import { describe, expect, it } from "vitest";

import { attentionItems } from "@/features/dashboard/utils/attention-items.ts";

const now = new Date("2026-12-22T12:00:00Z");

// The items of this data, without repositories, keys and packages by default.
function itemsOf(data: Partial<Parameters<typeof attentionItems>[0]>) {
  return attentionItems({ repositories: [], signingKeys: [], overview: [], now, ...data });
}

// The kinds of the items for a key with this expiry that a repository links.
function kindsOfExpiry(expiresAt: string | null | undefined) {
  return itemsOf({
    repositories: [{ id: "r1", name: "internal", signingKeyId: "k1" }],
    signingKeys: [{ id: "k1", name: "release", expiresAt }],
  }).map(({ kind }) => kind);
}

describe("attentionItems", () => {
  it("lists every kind, the most urgent first", () => {
    const items = itemsOf({
      repositories: [
        { id: "r1", name: "internal", signingKeyId: "soon" },
        { id: "r2", name: "el9", signingKeyId: "expired" },
        { id: "r3", name: "public", signingKeyId: null },
      ],
      signingKeys: [
        { id: "soon", name: "a", expiresAt: "2027-01-01T00:00:00Z" },
        { id: "expired", name: "b", expiresAt: "2026-12-01T00:00:00Z" },
      ],
      overview: [{ repositoryId: "r3", packages: 3, unpublished: 1 }],
    });

    expect(items.map(({ kind }) => kind)).toEqual([
      "expiredKey",
      "expiringKey",
      "unsignedRepositories",
      "unpublishedPackages",
    ]);
  });

  it("leaves out a key that no repository links", () => {
    expect(
      itemsOf({
        repositories: [{ id: "r1", name: "internal", signingKeyId: "other" }],
        signingKeys: [{ id: "k1", name: "release", expiresAt: "2026-12-01T00:00:00Z" }],
      }),
    ).toEqual([]);
  });

  it("names every repository of a key that several link, once and by name", () => {
    expect(
      itemsOf({
        repositories: [
          { id: "r1", name: "internal", signingKeyId: "k1" },
          { id: "r2", name: "el9", signingKeyId: "k1" },
        ],
        signingKeys: [{ id: "k1", name: "release", expiresAt: "2026-12-01T00:00:00Z" }],
      }),
    ).toEqual([
      {
        kind: "expiredKey",
        key: { id: "k1", name: "release" },
        expiresAt: "2026-12-01T00:00:00Z",
        repositories: [
          { id: "r2", name: "el9" },
          { id: "r1", name: "internal" },
        ],
      },
    ]);
  });

  it.each([
    ["at its expiry", "2026-12-22T12:00:00Z", ["expiredKey"]],
    ["a second before its expiry", "2026-12-22T12:00:01Z", ["expiringKey"]],
    ["30 days before its expiry", "2027-01-21T12:00:00Z", ["expiringKey"]],
    ["earlier than that", "2027-01-21T12:00:01Z", []],
    ["without an expiry", null, []],
    ["with a hidden expiry", undefined, []],
  ])("takes a key %s for %3$j", (_, expiresAt, kinds) => {
    expect(kindsOfExpiry(expiresAt)).toEqual(kinds);
  });

  it("puts the keys that failed to load before the other items", () => {
    const items = itemsOf({
      repositories: [
        { id: "r1", name: "internal", signingKeyId: "k1" },
        { id: "r2", name: "public", signingKeyId: null },
      ],
      signingKeys: undefined,
      overview: [{ repositoryId: "r2", packages: 3, unpublished: 1 }],
    });

    expect(items.map(({ kind }) => kind)).toEqual([
      "missingKeys",
      "unsignedRepositories",
      "unpublishedPackages",
    ]);
  });

  it("leaves out the keys that failed to load when no repository links one", () => {
    expect(
      itemsOf({
        repositories: [
          { id: "r1", name: "public", signingKeyId: null },
          { id: "r2", name: "hidden" },
        ],
        signingKeys: undefined,
      }),
    ).toEqual([]);
  });

  it("lists the unsigned repositories with packages, not those whose key is hidden", () => {
    expect(
      itemsOf({
        repositories: [
          { id: "unsigned", name: "public", signingKeyId: null },
          { id: "empty", name: "empty", signingKeyId: null },
          { id: "hidden", name: "hidden" },
        ],
        overview: [
          { repositoryId: "unsigned", packages: 1, unpublished: 0 },
          { repositoryId: "empty", packages: 0, unpublished: 0 },
          { repositoryId: "hidden", packages: 1, unpublished: 0 },
        ],
      }),
    ).toEqual([
      { kind: "unsignedRepositories", repositories: [{ id: "unsigned", name: "public" }] },
    ]);
  });

  it("counts the unpublished packages, without those of a hidden number", () => {
    expect(
      itemsOf({
        repositories: [{ id: "r1", name: "public" }, { id: "r2" }, { id: "r3" }, { id: "r4" }],
        overview: [
          { repositoryId: "r1", packages: 5, unpublished: 2 },
          { repositoryId: "r2", packages: 9, unpublished: 3 },
          { repositoryId: "r3", packages: 9 },
          { repositoryId: "r4", packages: 9, unpublished: 0 },
        ],
      }),
    ).toEqual([
      {
        kind: "unpublishedPackages",
        count: 5,
        repositories: [
          { id: "r1", name: "public", count: 2 },
          { id: "r2", name: "r2", count: 3 },
        ],
      },
    ]);
  });

  it("knows nothing of the packages without the overview", () => {
    expect(
      itemsOf({
        repositories: [{ id: "r1", name: "internal", signingKeyId: null }],
        overview: undefined,
      }),
    ).toEqual([]);
  });
});
