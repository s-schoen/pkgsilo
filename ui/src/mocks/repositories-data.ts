import { adminId, idOf } from "@/mocks/identities-data.ts";
import { fixedSigningKeys } from "@/mocks/signing-keys-data.ts";

import type { RepositoryResponse } from "@/api/gen/client/model/repositoryResponse.ts";

// The signing keys that sign the repositories: releases never expires, nightly-2025 expired, and
// partners expires soon.
const [{ id: releasesKeyId }, , { id: expiredKeyId }, { id: expiringKeyId }] = fixedSigningKeys;

// The repositories that the mock API starts with, on every page load: deb and rpm repositories by
// the admin or by people among the fixed identities, some described in Markdown over several lines, one
// without a description, and some edited since. internal and public are signed with the key
// releases, nightly with one that expired, partners with one that expires soon, and the others are
// unsigned. They're in the order the API lists them: by creation, then by id.
export const fixedRepositories: ReadonlyArray<RepositoryResponse> = [
  {
    id: "00000000-0000-4000-8000-000000000401",
    name: "internal",
    format: "deb",
    description: `Packages that the team builds for its **own** servers, published by CI from \`main\`.
See the [handbook](https://example.org/handbook/packages) before you add one.

## Channels

- **bookworm**: the servers that are in use
- **trixie**: the next release

## Try a build first

\`\`\`sh
dpkg-buildpackage --build=binary
sudo apt-get install ../tool_1.0_amd64.deb
\`\`\``,
    signingKeyId: releasesKeyId,
    createdBy: adminId,
    updatedBy: adminId,
    createdAt: "2026-01-06T10:00:00Z",
    updatedAt: "2026-01-06T10:00:00Z",
  },
  {
    id: "00000000-0000-4000-8000-000000000402",
    name: "internal-el9",
    format: "rpm",
    description: "The internal packages, rebuilt for Enterprise Linux 9.",
    signingKeyId: null,
    createdBy: adminId,
    updatedBy: idOf("grace.hopper"),
    createdAt: "2026-01-06T10:05:00Z",
    updatedAt: "2026-02-11T14:20:00Z",
  },
  {
    id: "00000000-0000-4000-8000-000000000403",
    name: "public",
    format: "deb",
    description: `Released packages for customers.

* **stable**: what we support
* **testing**: release candidates`,
    signingKeyId: releasesKeyId,
    createdBy: idOf("grace.hopper"),
    updatedBy: idOf("grace.hopper"),
    createdAt: "2026-03-02T09:30:00Z",
    updatedAt: "2026-03-02T09:30:00Z",
  },
  {
    id: "00000000-0000-4000-8000-000000000404",
    name: "third-party",
    format: "rpm",
    description: "",
    signingKeyId: null,
    createdBy: idOf("barbara.liskov"),
    updatedBy: idOf("barbara.liskov"),
    createdAt: "2026-09-14T08:15:00Z",
    updatedAt: "2026-09-14T08:15:00Z",
  },
  {
    id: "00000000-0000-4000-8000-000000000405",
    name: "nightly",
    format: "deb",
    description: "Nightly builds, for testing only.",
    signingKeyId: expiredKeyId,
    createdBy: adminId,
    updatedBy: adminId,
    createdAt: "2026-09-20T06:00:00Z",
    updatedAt: "2026-09-20T06:00:00Z",
  },
  {
    id: "00000000-0000-4000-8000-000000000406",
    name: "partners",
    format: "rpm",
    description: "Packages that partners install.",
    signingKeyId: expiringKeyId,
    createdBy: adminId,
    updatedBy: adminId,
    createdAt: "2026-10-05T13:00:00Z",
    updatedAt: "2026-10-05T13:00:00Z",
  },
];

// A distribution of a repository, as the mock API stores it: the API's DistributionResponse with
// the repository it belongs to.
export type DistributionRecord = {
  repositoryId: string;
  name: string;
  maxVersions: number;
  createdBy: string;
  updatedBy: string;
  createdAt: string;
  updatedAt: string;
};

// The distributions that the mock API starts with, on every page load: APT suites in the deb
// repositories internal and public, release directories in internal-el9, and none in the others. Only testing
// has a limit of versions, which the admin set after its creation.
// They're in the order the API lists them per repository: by creation, then by name.
export const fixedDistributions: ReadonlyArray<DistributionRecord> = [
  {
    repositoryId: fixedRepositories[0].id,
    name: "bookworm",
    maxVersions: 0,
    createdBy: adminId,
    updatedBy: adminId,
    createdAt: "2026-01-06T10:01:00Z",
    updatedAt: "2026-01-06T10:01:00Z",
  },
  {
    repositoryId: fixedRepositories[0].id,
    name: "trixie",
    maxVersions: 0,
    createdBy: adminId,
    updatedBy: adminId,
    createdAt: "2026-06-10T08:00:00Z",
    updatedAt: "2026-06-10T08:00:00Z",
  },
  {
    repositoryId: fixedRepositories[1].id,
    name: "el9",
    maxVersions: 0,
    createdBy: adminId,
    updatedBy: adminId,
    createdAt: "2026-01-06T10:06:00Z",
    updatedAt: "2026-01-06T10:06:00Z",
  },
  {
    repositoryId: fixedRepositories[2].id,
    name: "stable",
    maxVersions: 0,
    createdBy: idOf("grace.hopper"),
    updatedBy: idOf("grace.hopper"),
    createdAt: "2026-03-02T09:31:00Z",
    updatedAt: "2026-03-02T09:31:00Z",
  },
  {
    repositoryId: fixedRepositories[2].id,
    name: "testing",
    maxVersions: 3,
    createdBy: idOf("grace.hopper"),
    updatedBy: adminId,
    createdAt: "2026-03-02T09:31:00Z",
    updatedAt: "2026-07-01T12:00:00Z",
  },
];
