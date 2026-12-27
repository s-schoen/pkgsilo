import { StyleModule } from "style-mod";

// CodeMirror writes its CSS, in style modules, into a <style> element, which the UI's
// Content-Security-Policy blocks: the editor would render unstyled. This file replaces the function
// that does so, StyleModule.mount of style-mod, with one that puts the CSS into a constructed
// stylesheet, which the policy allows. Import it before the first editor mounts, as code-editor.tsx
// does. It works only while there's one copy of style-mod, the one that CodeMirror imports.

type Root = Document | ShadowRoot | DocumentOrShadowRoot;

type Mounted = { sheet: CSSStyleSheet; modules: Array<StyleModule> };

const mountedByRoot = new WeakMap<Root, Mounted>();

// Mounts the modules into the root, each only once, in their order: the rules of a later one win. As
// in style-mod, a module that's mounted already keeps its place, unless it contradicts the order.
StyleModule.mount = (root, modules) => {
  let mounted = mountedByRoot.get(root);
  if (mounted === undefined) {
    mounted = { sheet: new CSSStyleSheet(), modules: [] };
    mountedByRoot.set(root, mounted);
  }
  const { sheet, modules: order } = mounted;
  const wanted = (Array.isArray(modules) ? modules : [modules]) as ReadonlyArray<StyleModule>;

  let changed = false;
  // Where the next module goes at the earliest: right after the one before it.
  let next = 0;
  for (const module of wanted) {
    let index = order.indexOf(module);
    if (index !== -1 && index < next) {
      order.splice(index, 1);
      next--;
      index = -1;
    }
    if (index === -1) {
      order.splice(next, 0, module);
      index = next;
      changed = true;
    }
    next = index + 1;
  }

  if (changed) {
    sheet.replaceSync(order.map((module) => module.getRules()).join("\n"));
  }
  if (!root.adoptedStyleSheets.includes(sheet)) {
    root.adoptedStyleSheets = [sheet, ...root.adoptedStyleSheets];
  }
};
