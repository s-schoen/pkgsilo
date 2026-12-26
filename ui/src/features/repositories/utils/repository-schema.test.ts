import { describe, expect, it } from "vitest";

import {
  distributionNameSchema,
  highestMaxVersions,
  maxVersionsOf,
  maxVersionsSchema,
  newRepositoryFormSchema,
  repositoryDescriptionSchema,
  repositoryNameSchema,
} from "@/features/repositories/utils/repository-schema.ts";
import { m } from "@/paraglide/messages.js";

import type { z } from "zod/v4";

// The first message of schema for value, or undefined for a valid one.
function errorOf(schema: z.ZodType, value: unknown) {
  return schema.safeParse(value).error?.issues[0]?.message;
}

describe("repositoryNameSchema", () => {
  it.each(["a", "internal", "team-a.internal_v2", "el9", "a".repeat(64)])("accepts %s", (value) => {
    expect(errorOf(repositoryNameSchema, value)).toBeUndefined();
  });

  it("requires a name", () => {
    expect(errorOf(repositoryNameSchema, "")).toBe(m.repositoryNameRequired());
  });

  it.each(["Internal", "team--a", "-team", "team-", "team a", "team/a", "a".repeat(65)])(
    "rejects %j",
    (value) => {
      expect(errorOf(repositoryNameSchema, value)).toBe(m.repositoryNameInvalid());
    },
  );
});

describe("repositoryDescriptionSchema", () => {
  it.each(["", "Team packages", "# Internal\r\n\n* nightly\n\t* stable"])("accepts %j", (value) => {
    expect(errorOf(repositoryDescriptionSchema, value)).toBeUndefined();
  });

  it.each(["a\u0000b", "\u001b[31mred", "a\u0085b"])("rejects %j", (value) => {
    expect(errorOf(repositoryDescriptionSchema, value)).toBe(m.repositoryDescriptionInvalid());
  });
});

describe("newRepositoryFormSchema", () => {
  it("accepts a name, a format and an empty description", () => {
    expect(
      newRepositoryFormSchema.safeParse({
        name: "internal",
        format: "rpm",
        description: "",
        signingKey: "unsigned",
      }).success,
    ).toBe(true);
  });

  it("requires a format", () => {
    expect(
      errorOf(newRepositoryFormSchema, {
        name: "internal",
        format: null,
        description: "",
        signingKey: "unsigned",
      }),
    ).toBe(m.repositoryFormatRequired());
  });

  it("checks the name's rules", () => {
    expect(
      errorOf(newRepositoryFormSchema, {
        name: "Internal",
        format: "deb",
        description: "",
        signingKey: "unsigned",
      }),
    ).toBe(m.repositoryNameInvalid());
  });
});

describe("distributionNameSchema", () => {
  it.each(["a", "bookworm", "el9.4", "stable-updates", "a".repeat(64)])("accepts %s", (value) => {
    expect(errorOf(distributionNameSchema, value)).toBeUndefined();
  });

  it("requires a name", () => {
    expect(errorOf(distributionNameSchema, "")).toBe(m.repositoryDistributionNameRequired());
  });

  it.each(["Bookworm", "stable--updates", "-sid", "sid-", "sid main", "a/b", "a".repeat(65)])(
    "rejects %j",
    (value) => {
      expect(errorOf(distributionNameSchema, value)).toBe(m.repositoryDistributionNameInvalid());
    },
  );
});

describe("maxVersionsSchema", () => {
  it.each([0, 1, highestMaxVersions, null])("accepts %s", (value) => {
    expect(maxVersionsSchema.safeParse(value).success).toBe(true);
  });

  it.each([-1, 1.5, highestMaxVersions + 1, Number.NaN])("rejects %s", (value) => {
    expect(maxVersionsSchema.safeParse(value).success).toBe(false);
  });
});

describe("maxVersionsOf", () => {
  it("takes an empty field for 0, and a number as it is", () => {
    expect(maxVersionsOf(null)).toBe(0);
    expect(maxVersionsOf(3)).toBe(3);
  });
});
