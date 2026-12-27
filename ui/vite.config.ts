import { readFileSync } from "node:fs";
import { URL, fileURLToPath } from "node:url";

import { paraglideVitePlugin } from "@inlang/paraglide-js";
import { lezer } from "@lezer/generator/rollup";
import optimizeLocales from "@react-aria/optimize-locales-plugin";
import { devtools } from "@tanstack/devtools-vite";
import { tanstackRouter } from "@tanstack/router-plugin/vite";
import react from "@vitejs/plugin-react";
import { msw } from "msw/vite";
import { defineConfig } from "vite";

// The locales of the UI, from the project of the messages.
const { locales } = JSON.parse(
  readFileSync(new URL("./project.inlang/settings.json", import.meta.url), "utf8"),
) as { locales: Array<string> };

// The app's dev server and build, not Storybook (whose CLI sets STORYBOOK) or Vitest (VITEST), which
// build the stories and tests with this config too: the devtools and the proxy below are the app's.
const app = !process.env["STORYBOOK"] && !process.env["VITEST"];

// The build goes to dist/, which the Go binary embeds with -tags webui (embed.go). The dev server
// proxies the API and MCP to the server of `task run`, or, in mock mode (`task ui:dev:mock`), the
// browser answers the API (src/mocks/). vitest.config.ts adds the tests.
export default defineConfig(({ mode }) => ({
  plugins: [
    // TanStack Devtools (src/main.tsx) for the dev server only: it strips them from the build.
    app && devtools(),
    // Mock mode: serves the service worker of MSW, which src/mocks/browser.ts registers. The mode is
    // the dev server's (`vite --mode mock`), so a build never gets the worker or the mocks.
    app && mode === "mock" && msw({ mode: "worker-only" }),
    // Generates src/app/routeTree.gen.ts from src/app/routes/ for the dev server, the build and the
    // tests, and splits each route's component into its own chunk. It reads tsr.config.json, as the
    // routes script in package.json does, and its options here take precedence. It must come before
    // react().
    // The tests don't split: a split component would load, through its whole tree of modules, in the
    // first test that renders its route, under that test's timeout. Unsplit, it loads with the route
    // tree when the test file imports it, which no timeout limits.
    tanstackRouter({ autoCodeSplitting: !process.env["VITEST"] }),
    react(),
    // Compiles a grammar (*.grammar) into its parser when a module imports it.
    lezer(),
    // Compiles messages/ into src/paraglide/ for the dev server, the build and the tests. The i18n
    // script in package.json compiles the same for the type check: keep the options in step.
    paraglideVitePlugin({
      project: "./project.inlang",
      outdir: "./src/paraglide",
      // The browser's language, else English. localStorage goes first once the UI can switch the
      // language: the runtime stores the first locale it detects there, which would then stick.
      strategy: ["preferredLanguage", "baseLocale"],
    }),
    // React Aria ships the strings and formats of ~30 languages (ComboBox, DatePicker, …): keep only
    // those of the UI's locales, each with all its regions ("de" keeps de-DE and de-AT).
    optimizeLocales.vite({ locales }),
  ],
  css: {
    // Lightning CSS instead of PostCSS, for the dev server, the build and the tests. It lowers
    // nesting and, with the draft, @custom-media for Vite's default target (baseline widely
    // available), the target of the JS and of the CSS minification as well: so no targets here.
    transformer: "lightningcss",
    lightningcss: {
      drafts: { customMedia: true },
      // The class names of a CSS module (*.module.css) name the file and the class, so that the
      // browser's devtools show where they come from. [local] goes last, as Lightning CSS requires
      // for the line names of a grid's areas.
      cssModules: { pattern: "[name]_[hash]_[local]" },
    },
  },
  optimizeDeps: {
    // Only the parsers that lezer() compiles import it, which Vite's scan for dependencies doesn't
    // see: it would bundle it while the page or the stories already run, and reload them.
    include: ["@lezer/lr"],
  },
  build: {
    outDir: "dist",
    emptyOutDir: true,
  },
  server: {
    // A key matches a URL that starts with it, or one that its pattern matches if it starts with ^.
    // So /api/ and /mcp alone, not a route of the UI that only begins with them, such as /api-keys.
    proxy: app
      ? {
          "/api/": "http://localhost:8080",
          "^/mcp(?:[/?]|$)": "http://localhost:8080",
        }
      : undefined,
  },
  resolve: {
    alias: {
      "@": fileURLToPath(new URL("./src", import.meta.url)),
    },
  },
}));
