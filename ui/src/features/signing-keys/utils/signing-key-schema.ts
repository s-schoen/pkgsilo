import {
  CalendarDate,
  getLocalTimeZone,
  parseAbsoluteToLocal,
  toCalendarDate,
} from "@internationalized/date";
import { z } from "zod/v4";

import {
  GenerateSigningKeyBody,
  ImportSigningKeyBody,
} from "@/api/gen/zod/signing-keys/signing-keys.zod.ts";
import { m } from "@/paraglide/messages.js";

import type { GenerateSigningKeyRequest } from "@/api/gen/client/model/generateSigningKeyRequest.ts";
import type { ImportSigningKeyRequest } from "@/api/gen/client/model/importSigningKeyRequest.ts";

// The rules of a signing key's fields, as the API's service checks them (feature/signingkey/service:
// NameRules, DescriptionRules, UserNameRules, UserEmailRules): the generated schemas check only the
// types, since the API states the rules in descriptions. The messages are functions, so that they
// follow the locale at the time of the check.

// 1 to 64 lowercase letters and digits, optionally separated by single '.', '_' or '-', as a
// repository's name.
const namePattern = /^(?=.{1,64}$)[a-z0-9]+(?:[._-][a-z0-9]+)*$/;

// A control character other than a tab or a line break, which a description may hold.
const controlCharacter = /[^\P{Cc}\t\n\r]/u;

// Any control character, which a user ID's name may not hold.
const anyControlCharacter = /\p{Cc}/u;

// The characters that an OpenPGP user ID's syntax uses around its parts.
const userIdSyntax = /[<>()]/;

// The longest name of a generated key's user ID, in characters (MaxUserNameLength).
const maxUserNameLength = 128;

// A signing key's name.
export const signingKeyNameSchema = GenerateSigningKeyBody.shape.name
  .refine((value) => value !== "", { error: () => m.signingKeyNameRequired() })
  .regex(namePattern, { error: () => m.signingKeyNameInvalid() });

// A signing key's description: any text, empty too, which may span lines, without control
// characters other than tabs and line breaks.
export const signingKeyDescriptionSchema = z
  .string()
  .refine((value) => !controlCharacter.test(value), {
    error: () => m.signingKeyDescriptionInvalid(),
  });

// The name in a generated key's user ID: 1 to 128 characters, not blank, without control characters
// and without '<', '>', '(' and ')'.
export const signingKeyUserNameSchema = GenerateSigningKeyBody.shape.userName
  .refine((value) => value.trim() !== "", { error: () => m.signingKeyUserNameRequired() })
  .refine(
    (value) =>
      // Characters as the API counts them: code points.
      Array.from(value).length <= maxUserNameLength &&
      !anyControlCharacter.test(value) &&
      !userIdSyntax.test(value),
    { error: () => m.signingKeyUserNameInvalid() },
  );

// The email address in a generated key's user ID, empty for none.
export const signingKeyUserEmailSchema = z
  .string()
  .refine((value) => value === "" || z.email().safeParse(value).success, {
    error: () => m.signingKeyUserEmailInvalid(),
  });

// The values of the Generate dialog's form: the expiry is the picked day, null for never.
export type GenerateSigningKeyFormValues = {
  name: string;
  description: string;
  userName: string;
  userEmail: string;
  expiresOn: CalendarDate | null;
};

// The rules of the Generate dialog's form: a name, a description, which may be empty, the user ID's
// name and email, which may be empty, and an expiry, which is none or a day from minDay on, so that
// the key expires in the future.
export function generateSigningKeyFormSchema(minDay: CalendarDate) {
  return z.object({
    name: signingKeyNameSchema,
    description: signingKeyDescriptionSchema,
    userName: signingKeyUserNameSchema,
    userEmail: signingKeyUserEmailSchema,
    expiresOn: signingKeyExpiresOnSchema(minDay),
  });
}

// The day that a key expires on, at its start in the local time zone: none (null) for never, or a
// day from minDay on, so that the key expires in the future.
export function signingKeyExpiresOnSchema(minDay: CalendarDate) {
  return z
    .instanceof(CalendarDate)
    .nullable()
    .refine((day) => day === null || day.compare(minDay) >= 0, {
      error: () => m.signingKeyExpiresOnPast(),
    });
}

// The API's expiry of a picked day: its start in the local time zone, as an ISO time; null for
// never.
export function expiresAtOfDay(day: CalendarDate | null): string | null {
  return day === null ? null : day.toDate(getLocalTimeZone()).toISOString();
}

// The day, in the local time zone, of the API's expiry; null for never.
export function dayOfExpiresAt(expiresAt: string | null): CalendarDate | null {
  return expiresAt === null ? null : toCalendarDate(parseAbsoluteToLocal(expiresAt));
}

// What the Generate dialog may set besides the name and the user ID's name: a description and an
// expiry, as far as the actor may create them.
export type SigningKeyCreateFields = { description: boolean; expiresAt: boolean };

// The generate request of the dialog's values: an empty description or email is left out, and so
// is an expiry that the actor may not set or that's none; a picked day expires at its start in the
// local time zone.
export function generateSigningKeyRequest(
  values: GenerateSigningKeyFormValues,
  fields: SigningKeyCreateFields,
): GenerateSigningKeyRequest {
  const request: GenerateSigningKeyRequest = { name: values.name, userName: values.userName };
  if (fields.description && values.description !== "") {
    request.description = values.description;
  }
  if (values.userEmail !== "") {
    request.userEmail = values.userEmail;
  }
  if (fields.expiresAt && values.expiresOn !== null) {
    request.expiresAt = expiresAtOfDay(values.expiresOn);
  }
  return request;
}

// The values of the Import dialog's form: the key as a chosen file, null without one, or as pasted
// armored text, and the passphrase, empty for none.
export type ImportSigningKeyFormValues = {
  name: string;
  description: string;
  file: File | null;
  privateKey: string;
  passphrase: string;
};

// The rules of the Import dialog's form: a name, a description, which may be empty, and the key,
// either a chosen file or pasted text, not both.
export const importSigningKeyFormSchema = z
  .object({
    name: signingKeyNameSchema,
    description: signingKeyDescriptionSchema,
    file: z.instanceof(File).nullable(),
    privateKey: ImportSigningKeyBody.shape.privateKey,
    passphrase: z.string(),
  })
  .refine(({ file, privateKey }) => file !== null || privateKey.trim() !== "", {
    path: ["privateKey"],
    error: () => m.signingKeyImportKeyRequired(),
  })
  .refine(({ file, privateKey }) => file === null || privateKey.trim() === "", {
    path: ["privateKey"],
    error: () => m.signingKeyImportKeyTwice(),
  });

// The import request of the dialog's values, with the key's text, read from the file or pasted: an
// empty description, one that the actor may not set, or an empty passphrase is left out.
export function importSigningKeyRequest(
  values: ImportSigningKeyFormValues,
  privateKey: string,
  canCreateDescription: boolean,
): ImportSigningKeyRequest {
  const request: ImportSigningKeyRequest = { name: values.name, privateKey };
  if (canCreateDescription && values.description !== "") {
    request.description = values.description;
  }
  if (values.passphrase !== "") {
    request.passphrase = values.passphrase;
  }
  return request;
}
