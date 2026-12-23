import { getGroupsMock } from "@/api/gen/client/groups/groups.msw.ts";
import { getHealthMock } from "@/api/gen/client/health/health.msw.ts";
import { createAPIKeysHandlers } from "@/mocks/api-keys-handlers.ts";
import { createAPIKeysStore } from "@/mocks/api-keys-store.ts";
import { createGroupsHandlers } from "@/mocks/groups-handlers.ts";
import { createGroupsStore } from "@/mocks/groups-store.ts";
import { createIdentitiesHandlers } from "@/mocks/identities-handlers.ts";
import { createIdentitiesStore } from "@/mocks/identities-store.ts";
import { createPackagesHandlers } from "@/mocks/packages-handlers.ts";
import { createPackagesStore } from "@/mocks/packages-store.ts";
import { createPasswordsHandlers } from "@/mocks/passwords-handlers.ts";
import { createPasswordsStore } from "@/mocks/passwords-store.ts";
import { createPoliciesHandlers } from "@/mocks/policies-handlers.ts";
import { createPoliciesStore } from "@/mocks/policies-store.ts";
import { createRepositoriesHandlers } from "@/mocks/repositories-handlers.ts";
import { createRepositoriesStore } from "@/mocks/repositories-store.ts";
import { createSessionHandlers, requireActor } from "@/mocks/session-handlers.ts";
import { createMockSession } from "@/mocks/session.ts";
import { createSigningKeysHandlers } from "@/mocks/signing-keys-handlers.ts";
import { createSigningKeysStore } from "@/mocks/signing-keys-store.ts";

// The handlers of `task ui:dev:mock`. Orval generates the rest from the OpenAPI document, so every
// route of the API answers a response of its shape with random data: replace it with fixed data in
// a handler here once a view needs stable lists. MSW takes the first handler that matches, so the
// handlers that override a generated one come first.
//
// The session starts signed in as the admin, so that the UI needs no sign-in; signing in again
// picks a persona by its username (admin, reader or self, personas.ts), which decides the
// permissions, the allowedActions of identities, passwords, API keys, groups, policies,
// repositories, packages and signing keys, and which of their writes answer 403. The other resources' generated handlers don't check them.
// Setting or deleting the signed-in identity's password, or disabling it, signs it out, as the API
// ends the identity's sessions; deleting an identity drops its group memberships, deleting a repository its
// packages, and deleting a distribution its publications; a signing key that a repository links
// can't be deleted.
//
// The session, the identities, their credentials, the groups, the policies, the repositories with
// their packages, and the signing keys live in the page: each call starts anew with the fixed data, and browser.ts calls it once per
// page load, so the changes last until a reload.
export function createHandlers() {
  const session = createMockSession();
  const actor = () => requireActor(session);
  const store = createIdentitiesStore({ actorId: () => actor().id });
  const groups = createGroupsStore({ actorId: () => actor().id });
  const repositories = createRepositoriesStore({ actorId: () => actor().id });
  const packages = createPackagesStore({ actorId: () => actor().id });
  const signingKeys = createSigningKeysStore({
    actorId: () => actor().id,
    isLinked: repositories.linksSigningKey,
  });
  return [
    ...createSessionHandlers(session, store),
    ...createPasswordsHandlers(createPasswordsStore(), store, session),
    ...createAPIKeysHandlers(createAPIKeysStore(), store, actor),
    ...createIdentitiesHandlers(store, actor, groups.removeIdentity),
    ...createGroupsHandlers(groups, store, actor),
    ...createPoliciesHandlers(createPoliciesStore({ actorId: () => actor().id }), actor),
    ...createRepositoriesHandlers(
      repositories,
      actor,
      {
        repository: packages.removeRepository,
        distribution: packages.removeDistribution,
      },
      signingKeys,
    ),
    ...createPackagesHandlers(repositories, actor, packages),
    ...createSigningKeysHandlers(signingKeys, actor),
    ...getGroupsMock(),
    ...getHealthMock(),
  ];
}
