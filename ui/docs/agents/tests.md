# Tests

How to write the `*.test.ts(x)` files: the tests of hooks, routes, the client store and plain logic.

`task ui:test` runs the tests and the stories once, with coverage; `task ui:test:watch` reruns them on every change.
On every pull request and on `master`, the CI job `ui-test` runs the tests (`task ui:test:unit`) and the job `ui-stories` runs the stories (`task ui:test:stories`).
Each job uploads its coverage and JUnit report from `ui/build/` to Codecov, which merges them.
They run apart because the stories' Chromium would take the CPU that the tests' workers need.

- Vitest, configured in `vitest.config.ts` on top of `vite.config.ts`, has two projects: `unit` runs the tests (`*.test.ts`, `*.test.tsx`) in jsdom, and `storybook` runs every story in Chromium (`ui/docs/agents/stories.md`).
- `task ui:browsers`, a dependency of the tasks that run the stories, installs Playwright's Chromium unless it's there.
- Vitest's globals are off: import `describe`, `it` and `expect` from `vitest`.
- A test sits next to the code it tests, as `<name>.test.tsx`.
- Render with React Testing Library and query by role or label, as a user finds things; interact with `userEvent.setup()`.
  The jest-dom matchers, such as `toBeInTheDocument`, are loaded for every test.
- The Testing Library lint rules (eslint-plugin-testing-library, an ESLint plugin that oxlint runs) apply: await `userEvent` calls and `findBy` queries, and don't await the synchronous ones.
- Find the text that the user reads through its message, as in `getByText(m.welcome())` or `getByRole("link", { name: m.goHome() })`, never as a literal, so that rewording a message breaks no test.
  A test of the locale passes it (`{ locale: "en" }`): without it, the message follows the same locale as the component and can't tell a wrong one.
  No lint rule checks this.
- `signedIn()` from `@/test/session` signs in as `testIdentity`, who may do everything; a test of what a page hides replaces the permissions after it, in a later `server.use(permissions(["identity:read"]))`: MSW takes the handler registered last first.
- `policy-templates.test.ts` pins the Cedar of the policy templates in `feature/policy/testdata/templates/`, which the Go test `feature/policy/templates_test.go` uses as policies.
  After a deliberate change, rewrite the files with `task ui:test:unit -- policy-templates -u`, then run the Go test: the UI's tests can't tell whether a policy still works.
- `cedar-checks.test.ts` runs the policy editor's check on the files in `feature/policy/testdata/editor/`, and the Go test `TestChecker_EditorFiles` the server's: add a file for each new case (`ui/docs/agents/components.md`).
- MSW mocks the API: register the handlers a test needs with `server.use(…)`, `server` from `@/test/server`.
  They're removed after each test.
  Take a handler from the generated `src/api/gen/client/<tag>/<tag>.msw.ts`, such as `getGetGroupMockHandler({ data: { id: "…" } })`, which answers with faker data for the members that the argument leaves out, or pass a function to build the response from the request.
  Write an `http.get("/api/v1/…", …)` handler yourself for an error response.
- Render a component or hook that uses the API's hooks or a collection with `renderWithClient` or `renderHookWithClient` from `@/test/render`, which give each test its own `QueryClient` that doesn't retry and its own `DbClient` (`createTestClients` from `@/test/clients`, which each story gets too).
  A request that no handler takes rejects with an MSW error and never reaches the network.
- Render the whole app at a path with `renderRoute` from `@/test/render-route`.
  Under Vitest, the routes aren't split into chunks (`vite.config.ts`): importing `renderRoute` imports every route's component, so the app's code loads before the tests start, outside any test's timeout.
- Keep the default timeouts: 5 seconds for a test, 1 second for `findBy` and `waitFor`.
  A test that is only slow when it runs first in its file, or only under load, is loading code inside the test.
  Load that code before the tests start, as the route tree does, instead of raising the timeout.
- Vitest undoes `vi.spyOn`, `vi.stubEnv` and `vi.stubGlobal` before each test, so a test doesn't restore them itself.
- `src/test/setup.ts` runs before every test file.
  Coverage leaves out `src/test/`, `src/main.tsx`, the stories and the generated code.
- `setup.ts` replaces jsdom's `window.scrollTo`, which only logs that it isn't implemented, since the router restores the scroll position on navigation.
  It also gives `Range` a `getClientRects`, which jsdom lacks and CodeMirror calls: with it, `user.keyboard` and `user.paste` work in a `CodeEditor` after a click on it.
  `codeEditorText` from `@/test/code-editor` reads the text that the editor shows, in a story too, `codeEditorHintTexts` the hints in it, such as the names of objects, `codeEditorProblemTexts` the parts that are underlined for a problem, and `codeEditorVisibleLines`, only in a story, how many lines its box shows.
