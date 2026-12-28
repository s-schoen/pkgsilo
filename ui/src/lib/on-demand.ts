// A module that loads when it's needed: see onDemand().
export type OnDemand<Module> = {
  // Loads the module, once: a load that runs or succeeded is shared, and one that failed is
  // forgotten, so that the next call loads again.
  load: () => Promise<Module>;
  // The module, or undefined until it has loaded.
  loaded: () => Module | undefined;
};

// Wraps an import() whose module loads on demand. Create it once, outside the components, so that
// everything that needs the module shares one load:
// const markdownEditor = onDemand(() => import("@/components/markdown/markdown-editor.tsx"));
// React.lazy would keep a failed load until the user reloads the page.
export function onDemand<Module>(importModule: () => Promise<Module>): OnDemand<Module> {
  let loading: Promise<Module> | undefined;
  let loaded: Module | undefined;

  const importOnce = async () => {
    try {
      loaded = await importModule();
      return loaded;
    } catch (error) {
      loading = undefined;
      throw error;
    }
  };

  return {
    load: async () => {
      loading ??= importOnce();
      return loading;
    },
    loaded: () => loaded,
  };
}
