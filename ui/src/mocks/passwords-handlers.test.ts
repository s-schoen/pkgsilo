import { describe, expect, it } from "vitest";

import { deletePassword, getPassword, setPassword } from "@/api/gen/client/passwords/passwords.ts";
import { fixedPassword } from "@/mocks/credentials-data.ts";
import { adminId, readerId, selfId } from "@/mocks/identities-data.ts";
import { createIdentitiesStore } from "@/mocks/identities-store.ts";
import { createPasswordsHandlers } from "@/mocks/passwords-handlers.ts";
import { createPasswordsStore } from "@/mocks/passwords-store.ts";
import { createMockSession } from "@/mocks/session.ts";
import { errorOf } from "@/test/api-error.ts";
import { server } from "@/test/server.ts";

import type { Persona } from "@/mocks/personas.ts";

// An identity of the fixed ones without a password.
const withoutPasswordId = "00000000-0000-4000-8000-000000000119";
const unknownId = "00000000-0000-4000-8000-0000000000ff";

// Serves the fixed passwords to persona, and returns the session, which a request may end.
function serveAs(persona: Persona) {
  const session = createMockSession();
  session.signIn(persona);
  const identities = createIdentitiesStore({ actorId: () => adminId });
  server.use(...createPasswordsHandlers(createPasswordsStore(), identities, session));
  return session;
}

const passwordNotFound = {
  status: 404,
  info: {
    type: "https://pkgsilo/problems/password-not-found",
    title: "Password not found",
    status: 404,
    detail: "The identity has no password.",
  },
};

const forbidden = {
  status: 403,
  info: {
    type: "about:blank",
    title: "Forbidden",
    status: 403,
    detail: "The policies do not allow this action on the password.",
  },
};

// The handlers over the fixed passwords, through the generated client, as the UI calls them.
describe("createPasswordsHandlers for the admin", () => {
  it("gets a password with every action", async () => {
    serveAs("admin");

    const response = await getPassword(readerId);

    expect(response.status).toBe(200);
    expect(response.data.data).toEqual({
      setAt: expect.any(String) as string,
      allowedActions: ["password:delete", "password:change", "password:reset"],
    });
  });

  it("answers 404 for an identity without a password, or an unknown identity", async () => {
    serveAs("admin");

    expect(await errorOf(getPassword(withoutPasswordId))).toMatchObject(passwordNotFound);
    expect(await errorOf(getPassword(unknownId))).toMatchObject({
      status: 404,
      info: { type: "https://pkgsilo/problems/identity-not-found" },
    });
  });

  it("resets a password without the current one, a first one too", async () => {
    serveAs("admin");

    const reset = await setPassword(readerId, { newPassword: "new", currentPassword: "wrong" });
    const first = await setPassword(withoutPasswordId, { newPassword: "first" });

    expect(reset.status).toBe(200);
    expect(first.data.data.allowedActions).toContain("password:reset");
    expect(new Date(first.data.data.setAt ?? "").getTime()).toBeGreaterThan(Date.now() - 60_000);
    expect((await getPassword(withoutPasswordId)).status).toBe(200);
  });

  it("answers an empty new password with 422", async () => {
    serveAs("admin");

    expect(await errorOf(setPassword(readerId, { newPassword: "" }))).toMatchObject({
      status: 422,
      info: {
        type: "https://pkgsilo/problems/invalid-body",
        errors: [{ pointer: "#/newPassword", detail: "cannot be blank" }],
      },
    });
  });

  it("deletes a password, which then answers 404", async () => {
    serveAs("admin");

    expect((await deletePassword(readerId)).status).toBe(204);
    expect(await errorOf(getPassword(readerId))).toMatchObject(passwordNotFound);
    expect(await errorOf(deletePassword(readerId))).toMatchObject(passwordNotFound);
  });

  it("signs out when it sets or deletes its own password, and not another's", async () => {
    const session = serveAs("admin");

    await setPassword(readerId, { newPassword: "new" });
    expect(session.actor()?.id).toBe(adminId);

    const own = await setPassword("me", { newPassword: "new" });
    expect(own.data.data.setAt).toBeDefined();
    expect(session.actor()).toBeUndefined();

    session.signIn("admin");
    await deletePassword(adminId);
    expect(session.actor()).toBeUndefined();
  });
});

describe("createPasswordsHandlers for the reader", () => {
  it("reads a password, but may do nothing to it", async () => {
    serveAs("reader");

    expect((await getPassword("me")).data.data.allowedActions).toEqual([]);
    expect(
      await errorOf(setPassword("me", { newPassword: "new", currentPassword: fixedPassword })),
    ).toMatchObject(forbidden);
    expect(await errorOf(deletePassword(adminId))).toMatchObject(forbidden);
  });
});

describe("createPasswordsHandlers for self", () => {
  it("may change only its own password", async () => {
    serveAs("self");

    expect((await getPassword(selfId)).data.data.allowedActions).toEqual(["password:change"]);
    expect((await getPassword(adminId)).data.data.allowedActions).toEqual([]);
    expect(await errorOf(setPassword(adminId, { newPassword: "new" }))).toMatchObject(forbidden);
    expect(await errorOf(deletePassword(selfId))).toMatchObject(forbidden);
  });

  it("needs the right current password", async () => {
    serveAs("self");

    expect(await errorOf(setPassword("me", { newPassword: "new" }))).toMatchObject({
      status: 422,
      info: {
        type: "https://pkgsilo/problems/invalid-body",
        errors: [{ pointer: "#/currentPassword", detail: "is required to change the password" }],
      },
    });
    expect(
      await errorOf(setPassword("me", { newPassword: "new", currentPassword: "wrong" })),
    ).toMatchObject({
      status: 422,
      info: {
        errors: [{ pointer: "#/currentPassword", detail: "does not match the current password" }],
      },
    });
  });

  it("changes its own password, which signs it out", async () => {
    const session = serveAs("self");

    const changed = await setPassword("me", { newPassword: "new", currentPassword: fixedPassword });

    expect(changed.data.data.allowedActions).toEqual(["password:change"]);
    expect(session.actor()).toBeUndefined();
  });

  it("may not set a first password, which needs a reset", async () => {
    serveAs("self");

    expect(
      await errorOf(setPassword(withoutPasswordId, { newPassword: "new", currentPassword: "x" })),
    ).toMatchObject(passwordNotFound);
  });
});
