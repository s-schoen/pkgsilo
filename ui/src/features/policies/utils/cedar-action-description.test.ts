import { beforeEach, describe, expect, it, vi } from "vitest";

import { describeCedarAction } from "@/features/policies/utils/cedar-action-description.ts";
import { cedarActionGroups, cedarActions } from "@/features/policies/utils/cedar-schema.ts";
import { m } from "@/paraglide/messages.js";

const ids = [...cedarActions.keys(), ...cedarActionGroups.keys()];

function text(id: string): string | undefined {
  return describeCedarAction(id)
    ?.map((part) => part.text)
    .join("");
}

function useLanguage(language: string) {
  vi.spyOn(navigator, "languages", "get").mockReturnValue([language]);
}

describe("describeCedarAction", () => {
  // An action that this names needs a text in cedar-action-description.ts and the messages, and a new
  // entity type its name there.
  it("describes every action and group of the schema", () => {
    expect(ids.filter((id) => !text(id))).toEqual([]);
  });

  it("describes each of them differently, in each language", () => {
    const texts = ["en-US", "de-DE"].flatMap((language) => {
      useLanguage(language);
      return ids.map(text);
    });

    expect(texts.filter((other, index) => texts.indexOf(other) !== index)).toEqual([]);
  });

  it("describes no other action", () => {
    expect(describeCedarAction("repository:read:nope")).toBeUndefined();
    expect(describeCedarAction("nope")).toBeUndefined();
  });

  it("prefers the text of an action to the pattern", () => {
    expect(text("package:create")).toBe(m.cedarActionPackageCreate());
  });

  describe("in English", () => {
    beforeEach(() => {
      useLanguage("en-US");
    });

    it("marks the field as code", () => {
      expect(describeCedarAction("repository:read:name")).toEqual([
        { text: "Read the field ", isCode: false },
        { text: "name", isCode: true },
        { text: " of a repository.", isCode: false },
      ]);
    });
  });

  describe("in German", () => {
    beforeEach(() => {
      useLanguage("de-DE");
    });

    it("marks the field as code", () => {
      expect(describeCedarAction("repository:read:name")).toEqual([
        { text: "Das Feld ", isCode: false },
        { text: "name", isCode: true },
        { text: " eines Repositorys lesen.", isCode: false },
      ]);
    });

    it("uses the case that the sentence needs", () => {
      expect(text("apikey:delete")).toBe("Einen API-Schlüssel löschen.");
      expect(text("apikey:readFields")).toBe("Alle Felder eines API-Schlüssels lesen.");
    });
  });
});
