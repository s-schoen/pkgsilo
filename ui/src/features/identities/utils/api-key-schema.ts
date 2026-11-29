import { CalendarDate, getLocalTimeZone } from "@internationalized/date";
import { z } from "zod/v4";

import { CreateAPIKeyBody } from "@/api/gen/zod/api-keys/api-keys.zod.ts";
import { displayNamePattern } from "@/features/identities/utils/identity-schema.ts";
import { m } from "@/paraglide/messages.js";

import type { CreateKeyRequest } from "@/api/gen/client/model/createKeyRequest.ts";
import type { Key } from "react-aria-components/Select";

// The expiries that the create dialog offers: a number of days from the moment it's sent, never, or
// the start of a picked day.
export const apiKeyExpiries = ["30", "90", "365", "never", "custom"] as const;

export type APIKeyExpiry = (typeof apiKeyExpiries)[number];

// The expiry that the dialog starts with.
export const defaultAPIKeyExpiry: APIKeyExpiry = "90";

// The values of the create dialog's form: the name, the expiry's option (the Select's key), and the
// day that the custom expiry picks.
export type CreateAPIKeyFormValues = {
  name: string;
  expiry: Key | null;
  expiresOn: CalendarDate | null;
};

// An API key's name: the rules of a display name (feature/apikey/service): 1 to 128 characters,
// not all whitespace, without control characters such as line breaks.
export const apiKeyNameSchema = CreateAPIKeyBody.shape.name
  .refine((value) => value.trim() !== "", { error: () => m.apiKeyNameRequired() })
  .regex(displayNamePattern, { error: () => m.apiKeyNameInvalid() });

// The rules of the create dialog's form: a valid name, one of the expiries, and, for a custom one,
// a day after today, the first one that minDay names, so that the key expires in the future. The
// messages are functions, so that they follow the locale at the time of the check.
export function createAPIKeyFormSchema(minDay: CalendarDate) {
  return z
    .object({
      name: apiKeyNameSchema,
      expiry: z.enum(apiKeyExpiries),
      expiresOn: z.instanceof(CalendarDate).nullable(),
    })
    .refine(({ expiry, expiresOn }) => expiry !== "custom" || expiresOn !== null, {
      path: ["expiresOn"],
      error: () => m.apiKeyExpiresOnRequired(),
    })
    .refine(
      ({ expiry, expiresOn }) =>
        expiry !== "custom" || expiresOn === null || expiresOn.compare(minDay) >= 0,
      { path: ["expiresOn"], error: () => m.apiKeyExpiresOnPast() },
    );
}

const dayInMs = 24 * 60 * 60 * 1000;

// The create request of the dialog's values, at the moment now: a preset expires that many days
// from now, a custom day at its start in the local time zone, and never with null. Without
// canSetExpiry, the request has no expiry, and the key never expires.
export function createAPIKeyRequest(
  values: CreateAPIKeyFormValues,
  canSetExpiry: boolean,
  now: Date = new Date(),
): CreateKeyRequest {
  if (!canSetExpiry) {
    return { name: values.name };
  }
  return { name: values.name, expiresAt: expiresAtOf(values, now) };
}

function expiresAtOf({ expiry, expiresOn }: CreateAPIKeyFormValues, now: Date): string | null {
  switch (expiry) {
    case "never":
      return null;
    case "custom":
      if (expiresOn === null) {
        throw new Error("a custom expiry needs a day");
      }
      return expiresOn.toDate(getLocalTimeZone()).toISOString();
    default:
      return new Date(now.getTime() + Number(expiry) * dayInMs).toISOString();
  }
}
