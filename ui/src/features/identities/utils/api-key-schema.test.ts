import { CalendarDate, getLocalTimeZone } from "@internationalized/date";
import { describe, expect, it } from "vitest";

import {
  apiKeyNameSchema,
  createAPIKeyFormSchema,
  createAPIKeyRequest,
} from "@/features/identities/utils/api-key-schema.ts";
import { m } from "@/paraglide/messages.js";

import type { CreateAPIKeyFormValues } from "@/features/identities/utils/api-key-schema.ts";

const tomorrow = new CalendarDate(2026, 11, 30);

function values(overrides: Partial<CreateAPIKeyFormValues> = {}): CreateAPIKeyFormValues {
  return { name: "ci", expiry: "90", expiresOn: null, ...overrides };
}

function errorsOf(input: CreateAPIKeyFormValues) {
  const result = createAPIKeyFormSchema(tomorrow).safeParse(input);
  return (result.error?.issues ?? []).map(({ path, message }) => ({
    path: path.join("."),
    message,
  }));
}

describe("apiKeyNameSchema", () => {
  it("takes a display name's characters", () => {
    expect(apiKeyNameSchema.safeParse("CI publish – nightly").success).toBe(true);
    expect(apiKeyNameSchema.safeParse("x".repeat(128)).success).toBe(true);
  });

  it("rejects an empty or blank name", () => {
    expect(apiKeyNameSchema.safeParse("").error?.issues[0]?.message).toBe(m.apiKeyNameRequired());
    expect(apiKeyNameSchema.safeParse("  ").error?.issues[0]?.message).toBe(m.apiKeyNameRequired());
  });

  it("rejects a line break and more than 128 characters", () => {
    expect(apiKeyNameSchema.safeParse("ci\npublish").error?.issues[0]?.message).toBe(
      m.apiKeyNameInvalid(),
    );
    expect(apiKeyNameSchema.safeParse("x".repeat(129)).error?.issues[0]?.message).toBe(
      m.apiKeyNameInvalid(),
    );
  });
});

describe("createAPIKeyFormSchema", () => {
  it("takes a preset or never without a day", () => {
    expect(errorsOf(values())).toEqual([]);
    expect(errorsOf(values({ expiry: "never" }))).toEqual([]);
  });

  it("asks a custom expiry for a day", () => {
    expect(errorsOf(values({ expiry: "custom" }))).toEqual([
      { path: "expiresOn", message: m.apiKeyExpiresOnRequired() },
    ]);
  });

  it("takes a custom day from the first allowed one on", () => {
    expect(errorsOf(values({ expiry: "custom", expiresOn: tomorrow }))).toEqual([]);
    expect(
      errorsOf(values({ expiry: "custom", expiresOn: new CalendarDate(2026, 11, 29) })),
    ).toEqual([{ path: "expiresOn", message: m.apiKeyExpiresOnPast() }]);
  });

  it("ignores a picked day once the expiry is a preset again", () => {
    expect(errorsOf(values({ expiresOn: new CalendarDate(2020, 1, 1) }))).toEqual([]);
  });

  it("rejects an expiry that isn't offered", () => {
    expect(errorsOf(values({ expiry: null })).map(({ path }) => path)).toEqual(["expiry"]);
  });
});

describe("createAPIKeyRequest", () => {
  const now = new Date("2026-11-29T10:00:00Z");

  it("expires a preset that many days from now", () => {
    expect(createAPIKeyRequest(values({ expiry: "30" }), true, now)).toEqual({
      name: "ci",
      expiresAt: "2026-12-29T10:00:00.000Z",
    });
    expect(createAPIKeyRequest(values({ expiry: "365" }), true, now).expiresAt).toBe(
      "2027-11-29T10:00:00.000Z",
    );
  });

  it("sends null for never", () => {
    expect(createAPIKeyRequest(values({ expiry: "never" }), true, now)).toEqual({
      name: "ci",
      expiresAt: null,
    });
  });

  it("expires a custom day at its start in the local time zone", () => {
    const request = createAPIKeyRequest(
      values({ expiry: "custom", expiresOn: tomorrow }),
      true,
      now,
    );
    expect(request.expiresAt).toBe(tomorrow.toDate(getLocalTimeZone()).toISOString());
  });

  it("sends no expiry without the permission to set it", () => {
    expect(createAPIKeyRequest(values({ expiry: "30" }), false, now)).toEqual({ name: "ci" });
  });
});
