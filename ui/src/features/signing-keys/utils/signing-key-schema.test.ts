import { CalendarDate, getLocalTimeZone } from "@internationalized/date";
import { describe, expect, it } from "vitest";

import {
  generateSigningKeyFormSchema,
  generateSigningKeyRequest,
  importSigningKeyFormSchema,
  importSigningKeyRequest,
  signingKeyDescriptionSchema,
  signingKeyNameSchema,
  signingKeyUserEmailSchema,
  signingKeyUserNameSchema,
} from "@/features/signing-keys/utils/signing-key-schema.ts";
import { m } from "@/paraglide/messages.js";

import type {
  GenerateSigningKeyFormValues,
  ImportSigningKeyFormValues,
} from "@/features/signing-keys/utils/signing-key-schema.ts";
import type { z } from "zod/v4";

// The first message of schema for value, or undefined for a valid one.
function errorOf(schema: z.ZodType, value: unknown) {
  return schema.safeParse(value).error?.issues[0]?.message;
}

// The first issue of schema for value, with its path, or undefined for a valid one.
function issueOf(schema: z.ZodType, value: unknown) {
  const issue = schema.safeParse(value).error?.issues[0];
  return issue && { path: issue.path, message: issue.message };
}

const minDay = new CalendarDate(2026, 12, 9);

const generateValues: GenerateSigningKeyFormValues = {
  name: "releases",
  description: "",
  userName: "Example Releases",
  userEmail: "",
  expiresOn: null,
};

const importValues: ImportSigningKeyFormValues = {
  name: "legacy",
  description: "",
  file: null,
  privateKey: "-----BEGIN PGP PRIVATE KEY BLOCK-----",
  passphrase: "",
};

describe("signingKeyNameSchema", () => {
  it.each(["a", "releases", "team-a.releases_v2", "a".repeat(64)])("accepts %s", (value) => {
    expect(errorOf(signingKeyNameSchema, value)).toBeUndefined();
  });

  it("requires a name", () => {
    expect(errorOf(signingKeyNameSchema, "")).toBe(m.signingKeyNameRequired());
  });

  it.each(["Releases", "team--a", "-team", "team a", "a".repeat(65)])("rejects %j", (value) => {
    expect(errorOf(signingKeyNameSchema, value)).toBe(m.signingKeyNameInvalid());
  });
});

describe("signingKeyDescriptionSchema", () => {
  it.each(["", "Signs the releases", "a\r\n\tb"])("accepts %j", (value) => {
    expect(errorOf(signingKeyDescriptionSchema, value)).toBeUndefined();
  });

  it("rejects a control character", () => {
    expect(errorOf(signingKeyDescriptionSchema, "a\u0000b")).toBe(m.signingKeyDescriptionInvalid());
  });
});

describe("signingKeyUserNameSchema", () => {
  it.each(["Example Releases", "Jürgen Müller", "ä".repeat(128)])("accepts %j", (value) => {
    expect(errorOf(signingKeyUserNameSchema, value)).toBeUndefined();
  });

  it.each(["", "  "])("requires a name, not %j", (value) => {
    expect(errorOf(signingKeyUserNameSchema, value)).toBe(m.signingKeyUserNameRequired());
  });

  it.each(["a <b>", "a (b)", "a\nb", "a".repeat(129)])("rejects %j", (value) => {
    expect(errorOf(signingKeyUserNameSchema, value)).toBe(m.signingKeyUserNameInvalid());
  });
});

describe("signingKeyUserEmailSchema", () => {
  it.each(["", "releases@example.org"])("accepts %j", (value) => {
    expect(errorOf(signingKeyUserEmailSchema, value)).toBeUndefined();
  });

  it.each(["releases", "a <releases@example.org>"])("rejects %j", (value) => {
    expect(errorOf(signingKeyUserEmailSchema, value)).toBe(m.signingKeyUserEmailInvalid());
  });
});

describe("generateSigningKeyFormSchema", () => {
  it("accepts a key without an expiry", () => {
    expect(errorOf(generateSigningKeyFormSchema(minDay), generateValues)).toBeUndefined();
  });

  it("accepts an expiry from minDay on", () => {
    expect(
      errorOf(generateSigningKeyFormSchema(minDay), { ...generateValues, expiresOn: minDay }),
    ).toBeUndefined();
  });

  it("rejects an expiry before minDay", () => {
    expect(
      issueOf(generateSigningKeyFormSchema(minDay), {
        ...generateValues,
        expiresOn: minDay.subtract({ days: 1 }),
      }),
    ).toEqual({ path: ["expiresOn"], message: m.signingKeyExpiresOnPast() });
  });
});

describe("generateSigningKeyRequest", () => {
  const all = { description: true, expiresAt: true };

  it("leaves out an empty description and email, and a missing expiry", () => {
    expect(generateSigningKeyRequest(generateValues, all)).toEqual({
      name: "releases",
      userName: "Example Releases",
    });
  });

  it("sends every field that's set, the expiry at the start of its day", () => {
    expect(
      generateSigningKeyRequest(
        {
          ...generateValues,
          description: "Signs the releases",
          userEmail: "releases@example.org",
          expiresOn: minDay,
        },
        all,
      ),
    ).toEqual({
      name: "releases",
      description: "Signs the releases",
      userName: "Example Releases",
      userEmail: "releases@example.org",
      expiresAt: minDay.toDate(getLocalTimeZone()).toISOString(),
    });
  });

  it("leaves out the fields that the actor may not set", () => {
    expect(
      generateSigningKeyRequest(
        { ...generateValues, description: "Signs the releases", expiresOn: minDay },
        { description: false, expiresAt: false },
      ),
    ).toEqual({ name: "releases", userName: "Example Releases" });
  });
});

describe("importSigningKeyFormSchema", () => {
  const file = new File(["key"], "key.asc");

  it("accepts a pasted key", () => {
    expect(errorOf(importSigningKeyFormSchema, importValues)).toBeUndefined();
  });

  it("accepts a key file", () => {
    expect(
      errorOf(importSigningKeyFormSchema, { ...importValues, file, privateKey: "" }),
    ).toBeUndefined();
  });

  it("requires a key", () => {
    expect(issueOf(importSigningKeyFormSchema, { ...importValues, privateKey: " " })).toEqual({
      path: ["privateKey"],
      message: m.signingKeyImportKeyRequired(),
    });
  });

  it("rejects a file and a pasted key together", () => {
    expect(issueOf(importSigningKeyFormSchema, { ...importValues, file })).toEqual({
      path: ["privateKey"],
      message: m.signingKeyImportKeyTwice(),
    });
  });
});

describe("importSigningKeyRequest", () => {
  it("leaves out an empty description and passphrase", () => {
    expect(importSigningKeyRequest(importValues, "armor", true)).toEqual({
      name: "legacy",
      privateKey: "armor",
    });
  });

  it("sends the description and the passphrase", () => {
    expect(
      importSigningKeyRequest(
        { ...importValues, description: "Old key", passphrase: "secret" },
        "armor",
        true,
      ),
    ).toEqual({
      name: "legacy",
      description: "Old key",
      privateKey: "armor",
      passphrase: "secret",
    });
  });

  it("leaves out a description that the actor may not set", () => {
    expect(
      importSigningKeyRequest({ ...importValues, description: "Old key" }, "armor", false),
    ).toEqual({ name: "legacy", privateKey: "armor" });
  });
});
