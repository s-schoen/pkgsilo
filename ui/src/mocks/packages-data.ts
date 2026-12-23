import { adminId, idOf } from "@/mocks/identities-data.ts";
import { fixedRepositories } from "@/mocks/repositories-data.ts";

import type { PackageDependenciesResponseDependenciesItem } from "@/api/gen/client/model/packageDependenciesResponseDependenciesItem.ts";
import type { PackageResponse } from "@/api/gen/client/model/packageResponse.ts";
import type { RepositoryResponseFormat } from "@/api/gen/client/model/repositoryResponseFormat.ts";

// A package of a repository, as the mock API stores it: the API's PackageResponse, every field
// set, with the repository it belongs to. Its distributions and its publications, which name the same
// ones, are sorted by name, as the API's are.
export type PackageRecord = Required<Omit<PackageResponse, "allowedActions">> & {
  repositoryId: string;
};

// Who published a package into a distribution, and when.
export type PublicationRecord = PackageRecord["publications"][number];

// The name of a package's file, as the API derives it (A2): deb name_version_architecture.deb
// without the epoch, rpm name-version-release.architecture.rpm.
export function filenameOf(
  format: RepositoryResponseFormat,
  name: string,
  version: string,
  architecture: string,
): string {
  const withoutEpoch = version.replace(/^\d+:/, "");
  return format === "deb"
    ? `${name}_${withoutEpoch}_${architecture}.deb`
    : `${name}-${withoutEpoch}.${architecture}.rpm`;
}

// The parts of a fixed package that differ between them.
type Seed = {
  id: string;
  repository: (typeof fixedRepositories)[number];
  name: string;
  version: string;
  architecture: string;
  size: number;
  summary: string;
  description?: string;
  maintainer?: string;
  homepage?: string;
  distributions: Array<string>;
  createdBy?: string;
  createdAt: string;
  // Who published it into its distributions and when: by default, its uploader with the upload.
  published?: { createdBy: string | null; createdAt: string | null };
};

// The record of a fixed package, with a SHA-256 made of its id, so that each one differs.
function seed({
  repository,
  description = "",
  maintainer = "",
  homepage = "",
  createdBy = adminId,
  published,
  ...rest
}: Seed): PackageRecord {
  const { createdBy: publisher, createdAt: publishedAt } = published ?? {
    createdBy,
    createdAt: rest.createdAt,
  };
  return {
    ...rest,
    repositoryId: repository.id,
    filename: filenameOf(repository.format ?? "deb", rest.name, rest.version, rest.architecture),
    sha256: rest.id.replaceAll("-", "").padStart(64, "5"),
    description,
    maintainer,
    homepage,
    distributions: rest.distributions.toSorted(),
    publications: rest.distributions
      .toSorted()
      .map((distribution) => ({ distribution, createdBy: publisher, createdAt: publishedAt })),
    createdBy,
  };
}

const [internal, internalEl9, publicRepository] = fixedRepositories;
const teamMaintainer = "Platform Team <platform@example.com>";

// The packages that the mock API starts with, on every page load: several versions of hello in
// internal, one of them a release candidate in no distribution and one for another architecture,
// an `all` and a `noarch` package, an rpm in two architectures, packages published into one, two
// or no distributions, and none in third-party. They're in the order they were uploaded; the store
// sorts them as the API lists them.
export const fixedPackages: ReadonlyArray<PackageRecord> = [
  seed({
    id: "00000000-0000-4000-8000-000000000501",
    repository: internal,
    name: "hello",
    version: "2.9-1",
    architecture: "amd64",
    size: 52_340,
    summary: "example package based on GNU hello",
    description:
      "The GNU hello program produces a familiar, friendly greeting.\nIt allows non-programmers to use a classic computer science tool.",
    maintainer: teamMaintainer,
    homepage: "https://www.gnu.org/software/hello/",
    distributions: ["bookworm"],
    createdAt: "2026-01-07T09:00:00Z",
    // Published before pkgsilo recorded who did it.
    published: { createdBy: null, createdAt: null },
  }),
  seed({
    id: "00000000-0000-4000-8000-000000000502",
    repository: internal,
    name: "hello",
    version: "2.10-3",
    architecture: "amd64",
    size: 53_112,
    summary: "example package based on GNU hello",
    description: "The GNU hello program produces a familiar, friendly greeting.",
    maintainer: teamMaintainer,
    homepage: "https://www.gnu.org/software/hello/",
    distributions: ["bookworm", "trixie"],
    createdAt: "2026-02-03T11:30:00Z",
    published: { createdBy: idOf("grace.hopper"), createdAt: "2026-02-10T08:00:00Z" },
  }),
  seed({
    id: "00000000-0000-4000-8000-000000000503",
    repository: internal,
    name: "hello",
    version: "2.10-3",
    architecture: "arm64",
    size: 51_876,
    summary: "example package based on GNU hello",
    description: "The GNU hello program produces a familiar, friendly greeting.",
    maintainer: teamMaintainer,
    homepage: "https://www.gnu.org/software/hello/",
    distributions: ["trixie"],
    createdAt: "2026-02-03T11:31:00Z",
  }),
  seed({
    id: "00000000-0000-4000-8000-000000000504",
    repository: internal,
    name: "hello",
    version: "2.12~rc1-1",
    architecture: "amd64",
    size: 54_020,
    summary: "example package based on GNU hello",
    maintainer: teamMaintainer,
    distributions: [],
    createdBy: idOf("grace.hopper"),
    createdAt: "2026-06-11T15:45:00Z",
  }),
  seed({
    id: "00000000-0000-4000-8000-000000000505",
    repository: internal,
    name: "pkgsilo-agent",
    version: "1:1.4.0",
    architecture: "all",
    size: 8_412,
    summary: "configuration of the team's servers",
    description: "Installs the APT sources and the keys of the internal repositories.",
    maintainer: teamMaintainer,
    distributions: ["bookworm", "trixie"],
    createdAt: "2026-06-12T08:20:00Z",
  }),
  seed({
    id: "00000000-0000-4000-8000-000000000506",
    repository: internalEl9,
    name: "pkgsilo-agent",
    version: "1:1.4.0-1.el9",
    architecture: "noarch",
    size: 9_128,
    summary: "Configuration of the team's servers",
    description: "Installs the dnf repositories and the keys of the internal repositories.",
    maintainer: teamMaintainer,
    distributions: ["el9"],
    createdAt: "2026-06-12T08:25:00Z",
  }),
  seed({
    id: "00000000-0000-4000-8000-000000000507",
    repository: internalEl9,
    name: "openssl-tools",
    version: "3.0.7-27.el9",
    architecture: "x86_64",
    size: 92_604,
    summary: "Tools to manage the team's certificates",
    homepage: "https://www.openssl.org/",
    distributions: ["el9"],
    createdBy: idOf("grace.hopper"),
    createdAt: "2026-07-01T10:00:00Z",
  }),
  seed({
    id: "00000000-0000-4000-8000-000000000508",
    repository: internalEl9,
    name: "openssl-tools",
    version: "3.0.7-27.el9",
    architecture: "aarch64",
    size: 90_338,
    summary: "Tools to manage the team's certificates",
    homepage: "https://www.openssl.org/",
    distributions: ["el9"],
    createdBy: idOf("grace.hopper"),
    createdAt: "2026-07-01T10:01:00Z",
  }),
  seed({
    id: "00000000-0000-4000-8000-000000000509",
    repository: publicRepository,
    name: "hello-cli",
    version: "1.0.0-1",
    architecture: "amd64",
    size: 2_310_442,
    summary: "command-line client of the hello service",
    description: "Talks to the hello service.\n\nSee the homepage for the manual.",
    maintainer: "Grace Hopper <grace@example.com>",
    homepage: "https://example.com/hello-cli",
    distributions: ["stable", "testing"],
    createdBy: idOf("grace.hopper"),
    createdAt: "2026-03-05T12:00:00Z",
  }),
  seed({
    id: "00000000-0000-4000-8000-00000000050a",
    repository: publicRepository,
    name: "hello-cli",
    version: "1.1.0~rc1-1",
    architecture: "amd64",
    size: 2_402_117,
    summary: "command-line client of the hello service",
    description: "Talks to the hello service.\n\nSee the homepage for the manual.",
    maintainer: "Grace Hopper <grace@example.com>",
    homepage: "https://example.com/hello-cli",
    distributions: ["testing"],
    createdBy: idOf("grace.hopper"),
    createdAt: "2026-10-20T16:10:00Z",
  }),
];

// The dependencies that the fixed packages state, by package id, grouped as the API groups them: of
// both formats, a kind with more than the page shows at once (openssl-tools), and none for a
// package that's missing here, as an uploaded one is.
export const fixedDependencies: ReadonlyMap<
  string,
  Array<PackageDependenciesResponseDependenciesItem>
> = new Map([
  ["00000000-0000-4000-8000-000000000501", [{ kind: "depends", items: ["libc6 (>= 2.34)"] }]],
  [
    "00000000-0000-4000-8000-000000000502",
    [
      { kind: "preDepends", items: ["dpkg (>= 1.19.0)"] },
      { kind: "depends", items: ["libc6 (>= 2.34)", "default-mta | mail-transport-agent"] },
      { kind: "suggests", items: ["hello-doc"] },
      { kind: "breaks", items: ["hello-traditional (<< 2.9)"] },
      { kind: "replaces", items: ["hello-traditional"] },
      { kind: "provides", items: ["greeter (= 2.10)"] },
    ],
  ],
  [
    "00000000-0000-4000-8000-000000000507",
    [
      {
        kind: "requires",
        items: [
          "/usr/bin/bash",
          "ca-certificates",
          "coreutils",
          "libc.so.6(GLIBC_2.34)(64bit)",
          "libcrypto.so.3()(64bit)",
          "libcrypto.so.3(OPENSSL_3.0.0)(64bit)",
          "libssl.so.3()(64bit)",
          "libssl.so.3(OPENSSL_3.0.0)(64bit)",
          "openssl-libs >= 1:3.0.7",
          "p11-kit-trust",
          "rtld(GNU_HASH)",
          "sed",
        ],
      },
      { kind: "recommends", items: ["(gnutls-utils if gnutls)"] },
      { kind: "obsoletes", items: ["cert-tools < 3"] },
      {
        kind: "provides",
        items: ["openssl-tools = 3.0.7-27.el9", "openssl-tools(x86-64) = 3.0.7-27.el9"],
      },
    ],
  ],
]);

// The parts of a version: its epoch, and the rest, compared piece by piece.
function splitEpoch(version: string): [number, string] {
  const match = /^(\d+):(.*)$/.exec(version);
  return match === null ? [0, version] : [Number(match[1]), match[2]];
}

// The order of a character of a version's non-digit part, as dpkg orders it: ~ before everything,
// even the end, then the end, then letters, then the other characters.
function charOrder(char: string | undefined): number {
  if (char === undefined) return 0;
  if (char === "~") return -1;
  if (/[A-Za-z]/.test(char)) return char.charCodeAt(0);
  return char.charCodeAt(0) + 256;
}

// Compares two versions without epochs as dpkg does: alternating non-digit parts, compared
// character by character, and digit parts, compared as numbers.
function compareRest(a: string, b: string): number {
  let i = 0;
  let j = 0;
  while (i < a.length || j < b.length) {
    while ((i < a.length && !/\d/.test(a[i])) || (j < b.length && !/\d/.test(b[j]))) {
      const left = i < a.length && !/\d/.test(a[i]) ? a[i] : undefined;
      const right = j < b.length && !/\d/.test(b[j]) ? b[j] : undefined;
      const order = charOrder(left) - charOrder(right);
      if (order !== 0) return Math.sign(order);
      if (left !== undefined) i++;
      if (right !== undefined) j++;
    }
    const startA = i;
    const startB = j;
    while (i < a.length && /\d/.test(a[i])) i++;
    while (j < b.length && /\d/.test(b[j])) j++;
    const order = Number(a.slice(startA, i) || "0") - Number(b.slice(startB, j) || "0");
    if (order !== 0) return Math.sign(order);
  }
  return 0;
}

// Compares two versions of either format: the epochs, then the rest as dpkg does. Enough for the
// fixed packages and uploads; the API uses each format's own algorithm (core/packagefile).
export function compareVersions(a: string, b: string): number {
  const [epochA, restA] = splitEpoch(a);
  const [epochB, restB] = splitEpoch(b);
  return Math.sign(epochA - epochB) || compareRest(restA, restB);
}
