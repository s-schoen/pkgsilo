import { getListIdentitiesMockHandler } from "@/api/gen/client/identities/identities.msw.ts";
import { getGetPackageOverviewMockHandler } from "@/api/gen/client/package-overview/package-overview.msw.ts";
import { getListRepositoriesMockHandler } from "@/api/gen/client/repositories/repositories.msw.ts";
import { getListSigningKeysMockHandler } from "@/api/gen/client/signing-keys/signing-keys.msw.ts";
import { testIdentity } from "@/test/session.ts";

import type { PackageOverviewResponse } from "@/api/gen/client/model/packageOverviewResponse.ts";
import type { RepositoryResponse } from "@/api/gen/client/model/repositoryResponse.ts";
import type { SigningKeyResponse } from "@/api/gen/client/model/signingKeyResponse.ts";

type DashboardData = {
  repositories?: Array<RepositoryResponse>;
  signingKeys?: Array<SigningKeyResponse>;
  overview?: PackageOverviewResponse;
};

// The handlers of what the dashboard at / loads, for a test that renders it, on top of signedIn():
// the repositories, the signing keys and the package overview, empty by default, and testIdentity as
// the only identity.
export function dashboard({
  repositories = [],
  signingKeys = [],
  overview = {},
}: DashboardData = {}) {
  const pagination = { offset: 0, limit: 100, nextOffset: null };
  return [
    getListRepositoriesMockHandler({ data: repositories, pagination }),
    getListSigningKeysMockHandler({ data: signingKeys, pagination }),
    getListIdentitiesMockHandler({ data: [testIdentity], pagination }),
    getGetPackageOverviewMockHandler({
      data: { repositories: [], uploads: [], latest: [], ...overview },
    }),
  ];
}
