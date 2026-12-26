import { z } from "zod/v4";

import {
  CreateRepositoryBody,
  CreateRepositoryDistributionBody,
  PatchRepositoryBody,
} from "@/api/gen/zod/repositories/repositories.zod.ts";
import { m } from "@/paraglide/messages.js";

import type { RepositoryResponseFormat } from "@/api/gen/client/model/repositoryResponseFormat.ts";
import type { Key } from "react-aria-components/Select";

// The rules of a repository's fields, as the API's service checks them (feature/repository/service:
// NameRules, FormatRules, DescriptionRules, DistributionNameRules, the limit of versions): the generated schemas check only the types, since the
// API states the rules in descriptions. The messages are functions, so that they follow the locale
// at the time of the check.

// 1 to 64 lowercase letters and digits, optionally separated by single '.', '_' or '-', as a
// username's rules (feature/identity/service).
const namePattern = /^(?=.{1,64}$)[a-z0-9]+(?:[._-][a-z0-9]+)*$/;

// A control character other than a tab or a line break, which a description may hold.
const controlCharacter = /[^\P{Cc}\t\n\r]/u;

// A repository's name, which can't be changed once it's created.
export const repositoryNameSchema = CreateRepositoryBody.shape.name
  .refine((value) => value !== "", { error: () => m.repositoryNameRequired() })
  .regex(namePattern, { error: () => m.repositoryNameInvalid() });

// The formats of a repository, in the order the format picker offers them.
export const repositoryFormats = CreateRepositoryBody.shape.format.options;

// A repository's description: any text, empty too, which may span lines, without control characters
// other than tabs and line breaks.
export const repositoryDescriptionSchema = PatchRepositoryBody.shape.description
  .unwrap()
  .refine((value) => !controlCharacter.test(value), {
    error: () => m.repositoryDescriptionInvalid(),
  });

// The values of the create page's form: the picked format is null while there's none; the signing
// key is the picked option of its select (signingKeyOptions), Unsigned at first.
export type NewRepositoryFormValues = {
  name: string;
  format: RepositoryResponseFormat | null;
  description: string;
  signingKey: Key | null;
};

// The rules of the create page's form: a name, a picked format, a description, which may be
// empty, and a signing key's option, which the API checks.
export const newRepositoryFormSchema = z.object({
  signingKey: z.union([z.string(), z.number()]).nullable(),
  name: repositoryNameSchema,
  format: CreateRepositoryBody.shape.format
    .nullable()
    .refine((value) => value !== null, { error: () => m.repositoryFormatRequired() }),
  description: repositoryDescriptionSchema,
});

// A distribution's name, with the rules of a repository's, which can't be changed once it's
// created either.
export const distributionNameSchema = CreateRepositoryDistributionBody.shape.name
  .refine((value) => value !== "", { error: () => m.repositoryDistributionNameRequired() })
  .regex(namePattern, { error: () => m.repositoryDistributionNameInvalid() });

// The highest limit of versions that the API takes.
export const highestMaxVersions = 2_147_483_647;

// How many versions of each package a distribution keeps: a whole number, 0 for all of them. null
// is an empty field, which counts as 0 (maxVersionsOf).
export const maxVersionsSchema = CreateRepositoryDistributionBody.shape.maxVersions
  .unwrap()
  .min(0)
  .max(highestMaxVersions)
  .nullable();

// The limit of versions that a form's field stands for: an empty one keeps all versions, as 0 does,
// so that clearing the field never leads to a delete.
export function maxVersionsOf(value: number | null): number {
  return value ?? 0;
}

// The values of the create distribution dialog's form.
export type NewDistributionFormValues = { name: string; maxVersions: number | null };

// The rules of the create distribution dialog's form: a name and a limit of versions.
export const newDistributionFormSchema = z.object({
  name: distributionNameSchema,
  maxVersions: maxVersionsSchema,
});

// The values and the rules of the form of the dialog that changes a distribution's limit of
// versions.
export type ChangeMaxVersionsFormValues = Pick<NewDistributionFormValues, "maxVersions">;
export const changeMaxVersionsFormSchema = newDistributionFormSchema.pick({ maxVersions: true });
