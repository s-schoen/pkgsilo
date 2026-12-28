# AGENTS.md: the web UI

`ui/` is pkgsilo's web UI: a Vite + React + TypeScript app, managed with pnpm (Node and pnpm are pinned in `mise.toml`).
The Go binary embeds its build and serves it at `/` (`docs/agents/ui.md`).

## Stack

Versions are in `package.json`.

- React, TypeScript and Vite.
- React Aria Components as the base of the components, styled with CSS modules, which Vite compiles with Lightning CSS; Tabler's icons (`@tabler/icons-react`).
- TanStack Router (routes by file), Query (the API's data), DB (collections on the client), Form and Table (the state of the data table), Charts (only in `components/ui/chart/`).
  TanStack Devtools show their panels on the dev server only; add the panel of a new TanStack library in `main.tsx`.
- CodeMirror through `@uiw/react-codemirror`, whose component only `components/ui/code-editor/` renders, and whose CSS that folder puts into an adopted stylesheet, past the UI's Content-Security-Policy (`ui/docs/agents/components.md`).
- Lezer for the grammar of Cedar, the language of policies, which a Vite plugin compiles into CodeMirror's parser (`ui/docs/agents/components.md`).
  Markdown's parser comes from `@codemirror/lang-markdown` and `@lezer/markdown`; `MarkdownEditor` in `components/markdown/` is the editor with it.
- `react-markdown` with `remark-gfm` and `remark-breaks` renders Markdown on a page; only `Markdown` in `components/markdown/` imports them (`ui/docs/agents/components.md`).
- zod v4 for validation, imported from `zod/v4`.
- Orval generates the API client, its zod schemas and its MSW handlers from the OpenAPI document.
- Paraglide JS compiles the messages: English (`en`) is the base locale, German (`de`) the other one.
- Vitest (`vitest.config.ts`) with two projects: `unit` runs the tests in jsdom, `storybook` runs the stories in Chromium.
  Testing Library and MSW in both.
- Storybook with CSF Next and the addons for docs, a11y, Vitest and MCP.
- oxlint (type-aware, so it reports TypeScript's errors too) and oxfmt; stylelint for the CSS.

## Commands

Run the tasks from the repo root: each one generates the files it needs first, which a bare `pnpm` script skips.

- `task ui:storybook`: Storybook on `:6006` and its MCP server.
  Start it in the background before you work on components.
- `task ui:dev`: the Vite dev server, which proxies `/api/…` and `/mcp` to `task run` on `:8080`.
  Open the URL that Vite prints.
- `task ui:dev:mock`: the same dev server with no backend: a service worker (`src/mocks/`) answers `/api/…` in the browser, signed in as `admin` from the first request, with the generated MSW handlers' random data.
  Fix a response in `src/mocks/handlers.ts` once a view needs stable data.
  Sign out and in again with the username `reader` (may read, download packages and pull repositories) or `self` (may read, download packages, edit its own identity, change its own password, manage its own API keys and end its own sessions), any password, to see the UI with fewer permissions (`src/mocks/personas.ts`).
  Identities, passwords, API keys, sessions, groups with their members, policies, repositories with their distributions and packages, and signing keys keep their changes until a reload (a policy source needs a `permit` or `forbid`; the mock can't parse an uploaded package, so it derives one from the file's size, `src/mocks/packages-store.ts`; nor can it parse a signing key, so an import takes any single armored private key block with any passphrase and derives the key's fields from the text, `src/mocks/signing-keys-store.ts`); changing a password needs the current one, `password` (`src/mocks/credentials-data.ts`), and setting an identity's password or disabling it ends its sessions, which signs out the signed-in one.
- `task ui:test`: every test and story, with coverage.
  `task ui:test:unit` runs the tests alone, without a browser, and `task ui:test:stories` the stories alone: CI runs these two in separate jobs.
  `task ui:test:watch` reruns them all on every change.
- `task ui:lint`: oxlint with the type check, then stylelint on the CSS; every warning fails.
  `task ui:lint:fix` applies the fixes of both, such as stylelint's property order.
- `task ui:fmt`: oxfmt, which also sorts the imports and `package.json`.
- `task ui:gen:api`: the API client, after `go test ./app -run TestDocs -update` rewrote the OpenAPI document.
- `task ui:build`: the production build in `ui/dist/`, which `task build:prod` embeds.

The prek hooks `oxfmt` and `oxlint`, which runs `task ui:lint` and so stylelint too, run on a commit that touches `ui/`; `oxlint` also runs on one that changes `app/testdata/openapi.json`, which the API client is generated from, or `app/testdata/schema.json`, the Cedar schema that the policies feature imports.

## Layout and rules

`ui/src/` is cut by feature, like the Go service:

- `app/` assembles the UI: the router (`router.tsx`), the routes (`routes/`) and the clients of the router's context (`clients.ts`).
- `features/<feature>/` is one slice, with only the folders it needs: `components/`, `hooks/`, `api/` (query options and collections for the loaders), `types/`, `utils/`.
- `components/`, `hooks/`, `lib/` and `utils/` hold the code that features share; create such a folder when its first file comes.
  `components/ui/` is the UI library, which every view builds on.
- `styles/` holds the global CSS: the tokens, the base of the page and the breakpoints.
- `test/` holds the test helpers; `main.tsx` mounts the app.

Rules:

- Imports go one way: shared code (`api`, `components`, `hooks`, `lib`, `utils`) → `features` → `app`; `no-restricted-imports` in `oxlint.config.ts` checks it.
  A route composes features, and a feature may import another, as the groups feature imports the identities feature's names and avatars, but never in a cycle: `import/no-cycle` checks it.
  Every resource feature imports the permissions feature in its permissions hook (`ui/docs/agents/permissions.md`).
  When two features would need each other, the one that knows the other provides its component, and the route passes it into the other's page, such as a tab through a slot of the page.
- Import the file itself through the `@/` alias, as in `@/features/dashboard/components/dashboard-page.tsx`.
  A component of the UI library is the exception: import it by its folder, as `@/components/ui/button`, whose `index.ts` is its public API; `no-restricted-imports` checks it.
- File names are kebab-case, except the route files, whose names are the URL's syntax.
- Every text the user reads is a message (`m.welcome()`), and tests and stories find it through the message (`ui/docs/agents/translations.md`).
- The UI's Content-Security-Policy allows only its own files: scripts and styles live in files, and everything loads from the UI's origin (images may also be `data:` URLs).
  It forbids the code that zod compiles, so zod parses `jitless`: `@/lib/zod-jitless.ts` stays the first import of `main.tsx`, `src/test/setup.ts` and `.storybook/preview.tsx`, since zod reads the setting when it creates a schema, and no lint rule checks the order.
- `stylelint.config.ts` checks the CSS against the rules of the design (`ui/docs/agents/components.md`); each of its messages names the rule.
- `oxlint.config.ts` is oxlint's configuration, in TypeScript, so that its overrides share the options of `no-restricted-imports`: an override replaces a rule's options.
- Disable a lint rule with an `oxlint-disable` comment (oxlint ignores `eslint-disable`); an unused one is an error; Always add a comment on why you disable a rule
- In CSS, disable a stylelint rule with `/* stylelint-disable-next-line <rule> -- <why> */`: stylelint fails a disable without the description and an unused one.

## Generated files

Change the source; the tasks regenerate the output, which git ignores.

| Output                     | Source                                          |
| -------------------------- | ----------------------------------------------- |
| `src/api/gen/`             | `app/testdata/openapi.json` (`task ui:gen:api`) |
| `src/paraglide/`           | `messages/<locale>.json`                        |
| `src/app/routeTree.gen.ts` | the route files in `src/app/routes/`            |

## Testing strategy

- A component is tested by its stories: a story for each state it reaches, a play function for each interaction, and axe on every story, whose violations fail it.
- A hook, a route, the client store and plain logic are tested by a `*.test.ts(x)` next to the code.
- Both mock the API with the generated MSW handlers.

## Storybook MCP

`.mcp.json` registers the `storybook` server at `http://localhost:6006/mcp`, which `task ui:storybook` serves.
Agents connect to it when the session starts: when its tools are missing, start Storybook and search for them again, which makes Claude Code reconnect; ask the user to reconnect with `/mcp` only if they are still missing.

Follow the server's workflow.
Its guidance is generic, and this repo differs from it:

- Stories use CSF Next: `preview.meta({ component })` and `meta.story({ … })`, with `preview` from `#.storybook/preview`.
- The API is mocked with MSW, in `beforeEach: ({ msw }) => { msw.use(…); }`; there are no module mocks.
- A story pins a locale with `globals: { locale: "de" }`.
- `test-run` runs the stories while you iterate; `task ui:test` is the final pass, since it runs the tests too.

## Done

A UI change is done when:

- `task ui:lint` and `task ui:test` pass.
- The stories of every changed component cover its states.
- Every new message is in each locale's file.
- Your final reply lists the links from `stories-preview`.

## Topic docs

Read before you work on:

- **Design** (how a view or component looks: depth, sizes, typography, motion, Plane's recipes): `ui/docs/agents/design.md`.
- **Components and styling** (`src/components/ui/`, `*.module.css`, `src/styles/`, icons): `ui/docs/agents/components.md`.
- **Routes** (`src/app/routes/`, `router.tsx`, loaders, links, where a resource is created): `ui/docs/agents/routing.md`.
- **API calls** (the generated client and its hooks): `ui/docs/agents/api-client.md`.
- **Collections** (TanStack DB, `useLiveQuery`): `ui/docs/agents/client-store.md`.
- **Forms** (`useAppForm`, field components, zod schemas): `ui/docs/agents/forms.md`.
- **Messages** (`messages/`, locales): `ui/docs/agents/translations.md`.
- **Permissions** (hiding what the signed-in identity may not do, `use<Resource>Permissions`, route guards): `ui/docs/agents/permissions.md`.
- **Tests** (`*.test.ts(x)`, MSW, `@/test/render`): `ui/docs/agents/tests.md`.
- **Stories** (`*.stories.tsx`, `.storybook/`): `ui/docs/agents/stories.md`.
