import { StyleModule } from "style-mod";
import { beforeEach, describe, expect, it } from "vitest";

import "@/components/ui/code-editor/adopt-style-modules.ts";

const a = new StyleModule({ ".a": { color: "red" } });
const b = new StyleModule({ ".b": { color: "green" } });
const c = new StyleModule({ ".c": { color: "blue" } });

// A root of its own for each test, since a root keeps the modules that it got.
let root: ShadowRoot;

function selectors() {
  return root.adoptedStyleSheets.flatMap((sheet) =>
    Array.from(sheet.cssRules, (rule) => (rule as CSSStyleRule).selectorText),
  );
}

describe("StyleModule.mount", () => {
  beforeEach(() => {
    root = document.createElement("div").attachShadow({ mode: "open" });
  });

  it("adopts a stylesheet instead of adding a <style>", () => {
    StyleModule.mount(root, a);

    expect(selectors()).toEqual([".a"]);
    expect(root.querySelector("style")).toBeNull();
  });

  it("mounts the modules in their order, each only once", () => {
    StyleModule.mount(root, [a, c]);
    StyleModule.mount(root, [a, b, c]);
    StyleModule.mount(root, [a, b, c]);

    expect(selectors()).toEqual([".a", ".b", ".c"]);
    expect(root.adoptedStyleSheets).toHaveLength(1);
  });

  it("keeps the modules of another editor", () => {
    StyleModule.mount(root, [a, b]);
    StyleModule.mount(root, [c]);

    expect(selectors().toSorted()).toEqual([".a", ".b", ".c"]);
  });

  it("follows the order of the last call", () => {
    StyleModule.mount(root, [a, b, c]);
    StyleModule.mount(root, [c, a]);

    expect(selectors().indexOf(".c")).toBeLessThan(selectors().indexOf(".a"));
    expect(selectors()).toHaveLength(3);
  });

  it("puts its stylesheet before the others, which stay", () => {
    const other = new CSSStyleSheet();
    root.adoptedStyleSheets = [other];

    StyleModule.mount(root, a);

    expect(root.adoptedStyleSheets).toHaveLength(2);
    expect(root.adoptedStyleSheets[1]).toBe(other);
  });
});
