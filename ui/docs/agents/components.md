# Components and styling

How to build a component of the UI library, style it with a CSS module and the tokens, and show an icon.

## The library

- `src/components/ui/` is the UI library: one folder per component, named after it, with the component, its CSS module and its stories, as `button/button.tsx`, `button/button.module.css` and `button/button.stories.tsx`.
  A helper of one component only lives in its folder too.
- The folder's `index.ts` exports what other code uses, which imports it by the folder: `import { Button } from "@/components/ui/button";`, the stories too.
  The other files of the folder import each other by their path, as `button.tsx` imports `@/components/ui/button/button.module.css`, but never the files of another component, which `no-restricted-imports` checks.
  Storybook titles the stories `components/ui/<name>`: it drops a file name that repeats its folder's.
- A component wraps one of React Aria Components, imported from its subpath (`react-aria-components/Button`), which brings the behavior, the keyboard and the ARIA.
  The wrapper adds the look and the props of the project, such as `variant`.
  The data table (`data-table/`) is the one exception: it composes several (a `GridList` for the rows, a `Tree` for the rows in groups, a `Dialog` in each popover of its toolbar, and the library's components, as the `ContextMenu` of its rows and the `PreviewCard` of their property chips), since TanStack Table holds its state and React Aria only renders it.
  Its parts live in its folder, and `index.ts` exports `DataTable` and its types, and the URL's part: `dataTableSearchSchema` and `useDataTableSearch` (`ui/docs/agents/routing.md`).
- A component styles itself and takes no `className` or `style`: its parent lays it out in its own CSS module, with `gap` or a grid.
- `button/` is the reference component.
- A field (`text-field/`, `password-field/`, `number-field/`, `select/`, `combo-box/`, `date-picker/`, `checkbox/`, `checkbox-group/`, `file-field/`, `code-editor/`, `switch/`) takes `label`, `description` and `errorMessage` as messages, shows the error while `isInvalid` is set, and renders the parts of `field/` (`Label`, `Description`, `FieldError`) inside the React Aria field that it wraps.
  Its `validationBehavior` is always `"aria"`: a form's schema validates it, never the browser.
  A form binds it through `@/components/form` (`ui/docs/agents/forms.md`).
- A component that only React Aria's behavior needs, such as `MenuTrigger`, `TooltipTrigger`, `PreviewTrigger` or `DialogTrigger`, is re-exported as it is from the folder of the component it pairs with.

## The components

| Need                                              | Component                                                      |
| ------------------------------------------------- | -------------------------------------------------------------- |
| An action                                         | `button` (`isPending` while it runs)                           |
| Navigation                                        | `link`, `tabs` (a `Tab` with `href`)                           |
| The links between the app's pages                 | `nav-list` (`NavList`, `NavItem`)                              |
| Text input                                        | `text-field` (`TextField`, `TextArea`)                         |
| Code, with line numbers and a language            | `code-editor` (`CodeEditor`)                                   |
| Editing a text in Markdown, as a description      | `MarkdownEditor` (`@/components/markdown/markdown-editor.tsx`) |
| A button that opens an editor, loaded on demand   | `EditorButton` (`ui/docs/agents/forms.md`)                     |
| Showing a text in Markdown                        | `Markdown` (`@/components/markdown/markdown.tsx`)              |
| A password, with a toggle that shows it           | `password-field`                                               |
| A number, typed or stepped                        | `number-field` (`NaN` while empty)                             |
| A search, in a form or a toolbar                  | `search-field` (`variant="bare"` in a toolbar)                 |
| One of a few options                              | `select`                                                       |
| One of many options, by typing                    | `combo-box`                                                    |
| A day, typed or picked in a calendar              | `date-picker` (a `CalendarDate` of `@internationalized/date`)  |
| A yes or no that a form submits                   | `checkbox`                                                     |
| Any of a few options that a form submits          | `checkbox-group` (`CheckboxGroup` of `Checkbox`es)             |
| A file to choose, as an upload                    | `file-field`                                                   |
| A setting that applies at once                    | `switch`                                                       |
| Options that show or hide something, any of them  | `toggle-button` (`ToggleButton`, `ToggleButtonGroup`)          |
| A switch between a few views of the same content  | `toggle-button` (a group with `selectionMode="single"`)        |
| Filters to check, out of many, by searching       | `filter-list` (`FilterList`, `FilterListSection`)              |
| A page's list of items, to search, filter, order  | `data-table` (`DataTable`, `DataTableColumnDef`)               |
| Chips that the user removes, as active filters    | `tag-group` (`TagGroup`, `Tag`)                                |
| Actions of a row or a toolbar                     | `menu`                                                         |
| Actions at the pointer, on a right-click          | `menu` (`ContextMenu`)                                         |
| The name of an icon-only button                   | `tooltip`                                                      |
| A value to copy, as a new secret                  | `copy-button`                                                  |
| More about an element, on hover or focus          | `preview-card` (`PreviewCard`, `PreviewTrigger`)               |
| A task that interrupts the page                   | `modal`                                                        |
| A panel from the edge, as the small screen's menu | `drawer`                                                       |
| A question before an action that can't be undone  | `confirm-dialog`                                               |
| The outcome of an action                          | `toast` (`showToast()`; the root route renders the `Toaster`)  |
| A failure on the page itself, as a form's         | `alert`                                                        |
| Loading                                           | `spinner`                                                      |
| A status, or a row's property                     | `badge` (`variant="property"` for a data table's chip)         |
| An object's properties, in a details page         | `property-list` (`PropertyList`, `PropertyItem`)               |
| A value that the user edits in place, as a title  | `inline-edit` (`InlineEdit`, `InlineTextField`)                |
| Numbers to compare, as a ranking or over time     | `chart` (`BarChart`)                                           |
| A line that expands to more about it              | `disclosure` (`Disclosure`)                                    |
| A line between content                            | `separator`                                                    |
| Building blocks of the above                      | `field`, `popover`, `list-box`                                 |

`toast/` builds on React Aria's `UNSTABLE_` toasts: only that folder names them, so that a change of their API stays there.

`chart/` wraps TanStack Charts (`@tanstack/charts`, pinned to an exact version): only that folder imports it.

- It passes the library a renderer of its own (`chart-renderer.ts`), since the default one writes a `style` attribute into the markup that it sets through `innerHTML`, which the UI's Content-Security-Policy blocks.
  The renderer removes the attribute, and the CSS module sets its two properties.
  `bar-chart.test.tsx` fails if an upgrade writes another `style` attribute.
- The marks take the tokens as `fill="var(--color-…)"`, so a change of the color scheme needs no new drawing; the tooltip takes them through the library's `--ts-chart-tooltip-*` properties.
- The chart is an image to a screen reader, so `BarChart` also renders its values as a visually hidden table.

`code-editor/` wraps CodeMirror (`@uiw/react-codemirror`): only that folder renders the wrapper's component.
A language, as Cedar or Markdown, imports from the wrapper too, but only what it exports of CodeMirror, such as `keymap` or `Prec`.

- CodeMirror writes its CSS into a `<style>` element, which the UI's Content-Security-Policy blocks.
  So `adopt-style-modules.ts` replaces `StyleModule.mount` of `style-mod` with a function that puts the CSS into a constructed stylesheet in `document.adoptedStyleSheets`, which the policy allows.
  It works only while `style-mod`, a direct dependency for this, has a single copy; the story `StylesWithoutStyleElement` fails if an upgrade breaks it.
- That stylesheet comes after the UI's, so a CSS module loses against CodeMirror's own rules: style what's inside the editor in `code-editor-theme.ts`, with the tokens, and only its box in the CSS module.
- The wrapper turns on every extension that `basicSetup` doesn't name: after an upgrade, check its options for new ones.
- The wrapper sets a changed `value` with a transaction marked as `ExternalChange`, which `outsideChanges` in `code-editor.tsx` filters: it drops an outdated value, which the wrapper may still set 200 ms after the last key, and keeps the change out of the undo history.
  `code-editor.test.tsx` and the story `ChangedFromOutside` fail if an upgrade breaks it.
- Escape closes a dialog around the editor, as in every field, also while text is selected: `escapeForPage` in `code-editor.tsx` collapses the selection before CodeMirror's own binding would, which keeps the key.
- `mode="prose"` suits a text for people: long lines wrap, there are no line numbers, no bracket or quote closes by itself or stands out, and the browser checks the spelling, corrects and capitalizes.
  The font stays monospace.
- A language is a constant array of extensions, passed as `extensions`.
  It imports what it needs from `@codemirror/language` and `@lezer/highlight`, in the feature that it belongs to, or in `components/` if features share it.
- A language brings its suggestions through the `autocomplete` of its data (`cedarLanguage.data.of({ autocomplete: cedarCompletions })`): a function that takes CodeMirror's `CompletionContext` and returns `CodeEditorCompletion`s.
  These add an `icon`, the `__iconNode` of an icon's module, since CodeMirror takes DOM nodes and not React elements, and `opensNext`, which opens the list again after the pick.
  The function, or a fixed list of suggestions, has to be a constant: CodeMirror knows it by its identity.
  Everything else is generic, in `code-editor-completion.ts`: when the list opens, its keys (Enter and Tab pick, Escape closes, and Tab without a list moves the focus) and its icons; its look is in `code-editor-theme.ts`, as is that of every tooltip.
  A read-only editor suggests nothing.
- What a language needs from outside the text, such as the names of objects, may change while the editor is open: `codeEditorData` keeps it in the editor's state, where the language's extensions read it, and the prop `data` of `CodeEditor` changes it, for one kind of data or an array of them.
- `codeEditorHints` shows texts that are no part of the source, from a function of the editor's state.
  A screen reader reads them; the value, a copy and undo leave them out, and so does `codeEditorText` in the tests.
- `codeEditorHover` shows a tooltip about what the pointer rests on, as a DOM node from a function of the editor's state and the position, also in a read-only editor.
  The keyboard doesn't reach it, so nothing may depend on it.
  In a story, `userEvent.pointer(codeEditorPointer(editor, text))` hovers a piece of the text: `userEvent.hover` has no coordinates, which CodeMirror needs.
- `codeEditorProblems` underlines the errors and warnings that a function of the editor's state finds, once the user pauses for 750 ms, and again when the `codeEditorData` that it reads changes.
  A change of an underlined part takes its underline away at once.
  The message shows on hover, below "Error" or "Warning"; F8 goes to the next problem, shows its message and announces it to a screen reader.
  A read-only editor has none, and a problem never keeps a form from being submitted.
  A function that has to wait for something gets a call of its own, so that the other problems don't wait with it.
  In a story, wait for `codeEditorProblemTexts(editor, "error")` (`@/test/code-editor.ts`) with a timeout of 3 seconds or more.
  A story that ends with a problem not yet underlined waits for it too, as `cedar-editor.stories.tsx` does in `afterEach`: axe fails if the text changes while it checks.
- `closeBrackets` and `commentTokens` in the language's data say which brackets and quotes close by themselves, and what Ctrl+/ writes.
- A story that leaves a long list open turns axe's `scrollable-region-focusable` off for it, as `SuggestingActionGroups` does: the arrow keys scroll the list from the editor, which axe knows only of a combobox.
- Its colors are the `--color-syntax-*` tokens: a `tagHighlighter` maps the tags of the syntax to the classes of a CSS module, since a `HighlightStyle` would write the CSS in TypeScript, where stylelint doesn't check it.

`MarkdownEditor` (`src/components/markdown/markdown-editor.tsx`) is the `CodeEditor` in prose mode with Markdown, and a fixed hint below that says so.
In a form, use the `MarkdownEditor` of `@/components/form/markdown-editor.tsx` (`ui/docs/agents/forms.md`).

- `markdown-extensions.ts` builds the language, GitHub Flavored Markdown, from parts of `@codemirror/lang-markdown` and `@lezer/markdown`.
  Don't call the package's `markdown()`, which bundles HTML, CSS and JavaScript, and don't use its `markdownLanguage`, which adds subscript, superscript and emoji codes.
- The package's commands don't check whether the editor is read-only, so a read-only editor gets `markdownReadOnlyExtensions`, without the keys.
  Don't use its `pasteURLAsLink` either, which writes a link into code and around several paragraphs.
- `markdown-format.ts` holds the command of Ctrl+B and Ctrl+I, and the one that makes the selection a link when a URL is pasted.
  Both work on the syntax tree: a marker never goes around a block's own marker or into a link's URL or code, and only where Markdown takes it for one, which it doesn't between a letter and punctuation or next to a space inside.

`Markdown` (`src/components/markdown/markdown.tsx`) shows a text in GitHub Flavored Markdown on a page: `<Markdown text={description} />`, below a section's `<h2>`.
It builds React elements with `react-markdown`, never a string of HTML: don't add `rehype-raw`.

- The text's `#` is an `<h3>`, down to `<h6>`.
  A single line break stays one, and only two tildes strike through (`singleTilde: false`), as in the editor.
- Its own components check the URLs, since `react-markdown`'s check is off: only `http`, `https`, `mailto` and relative URLs become links, which open in a new tab.
  They're plain `<a>`s: the library's `Link` would read a relative URL as a route.
  A new element with a URL has to check it with `isLinkUrl` too.
- An image becomes a link to it, so that the page requests nothing from another server.
- `remark-html-as-text.ts` turns raw HTML into plain text, in a paragraph and with its line breaks.
- `markdown-boundary.tsx` shows a text that can't be rendered, such as one that's nested too deeply for the parser, as it is.
- Nothing limits what a text may cost: one that's made for it can freeze the page or crash the browser's tab.
  That's an accepted risk, since only those who may edit a description can write one.
- A table and a code block scroll in their own box, a named group that the keyboard reaches.
- The ids of the footnotes are fixed, so a page shows only one `Markdown`.

Cedar, the language of policies, is in `src/features/policies/`, and `CedarEditor` (`components/cedar-editor.tsx`) is the `CodeEditor` with it.
In a form, spread the props of `useCedarEditor` (`hooks/use-cedar-editor.ts`) into the form's `CodeEditor`.

- `utils/cedar.grammar` is its grammar, for Lezer.
  The plugin of `@lezer/generator` in `vite.config.ts` compiles it when a module imports it, for the app, Storybook and the tests, so there's no generated file; `src/grammar.d.ts` types the import.
  A conflict in the grammar fails that import with the generator's message.
- `utils/cedar-language.ts` puts the tags on the grammar's nodes, and `components/cedar-extensions.ts` the colors on the tags.
- The grammar follows cedar-go, which parses the policies on the server, but takes the words of the language, such as `action`, for no name of an attribute, so that an unfinished statement doesn't swallow the next one.
  An attribute of the server's schema with such a name needs a change there: until then, the editor's check calls it a syntax error.
- `utils/cedar-schema.ts` gives the entity types, actions and action groups of the server's schema, from `app/testdata/schema.json`, which `app/schema_test.go` pins.
  Import it only from code that loads with the editor, so that the other pages don't load the schema.
- `utils/cedar-action-description.ts` describes each action and action group in a sentence, in parts, since the name of a field shows as code.
  Its messages mark it with Paraglide's markup, `{#code}…{/code}`.
- `utils/cedar-statement.ts` works out what a statement can still mean, as the requests that its scope doesn't rule out, and `utils/cedar-expectation.ts` what's expected at a position, both from the syntax tree, which `utils/cedar-tree.ts` reads.
  They know nothing of CodeMirror's view, so unit tests cover them.
  An unfinished or unknown part of a statement rules out nothing.
  The tree has a comment as a node between any two others: step over it with `nodeAfter` and `childNodes`, never with `nextSibling`.
- `utils/cedar-suggestions.ts` turns what's expected at a position into suggestions, with what each writes and where the caret goes, and `components/cedar-completions.ts` turns these into CodeMirror's, with their icons.
  A new entity type needs an icon there.
  Before anything is typed, the list opens by itself only where nobody goes on to the next line, such as after an operator, but not in a list: Enter would pick the first suggestion instead of breaking the line (`opensByItself`).
- `utils/cedar-action-details.ts` collects what the editor tells about an action or a group, and `components/cedar-action-info.ts` renders it as DOM nodes, for the info beside the list and the tooltip.
  `components/cedar-object-info.ts` does the same for an object; both build on `components/cedar-info.ts`.
  `components/cedar-hover.ts` finds what the tooltip is about: an action, a group, or an object with the name after its ID.
- `hooks/use-cedar-objects.ts` loads the objects that a policy can name, in the background and only what the signed-in identity may list, and `components/cedar-objects-data.ts` holds them in the editor's state.
  `utils/cedar-objects.ts` looks an entity up in them and finds the names that show after the IDs.
  A list may load after the suggestions were asked for: `cedarLateCompletions` (`components/cedar-completions.ts`) then opens them again, since a source that waits for it would block the list's keys meanwhile.
- `hooks/use-cedar-distributions.ts` gives the function that loads a repository's distributions, once a statement names the repository and a suggestion needs them; the editor's state holds it too.
- `utils/cedar-checks.ts` finds the problems of a source.
  An error is what the server's check (`feature/policy/service/checks.go`) certainly rejects: a mistake in the syntax, an unknown type or action, a scope that fits no action, an attribute or context member that a possible request lacks, `has` with a name that no type declares, and the ID of a group or identity that's no UUID in lowercase.
  A warning is what the server saves although it never matches, such as `==` with an action group in a condition, or what the editor can't confirm, such as an object that isn't in the loaded list.
  Wrong types, unknown functions and methods, empty sets and the limits only show on save.
  Where it isn't certain, it says nothing: it leaves out the requests for which a test such as `is` or `has` could make the server skip a part of the condition (`undecidedRequests` in `utils/cedar-statement.ts`).
- `feature/policy/testdata/editor/` keeps the editor's check in step with the server's: `rejected/` has sources that the server rejects, and `saved/` those that it saves, where the name of one with a warning starts with `warning-`.
  `TestChecker_EditorFiles` in `feature/policy/service/checks_test.go` runs the server's check on them, and `utils/cedar-checks.test.ts` the editor's, with a list of the rejected ones that it leaves to the server.
  Add a file for each new case, in either check.
- `utils/cedar-syntax.cedar` has every construct of the syntax, for the tests and the stories: add a new one there.

A `data-table` column of the API's times, such as `createdAt`, sets `sortFn: "datetime"`: the default sort takes them for text and orders times within one second wrongly.

## CSS modules

- A component's styles live in `<name>.module.css` in its folder, imported as `styles` and applied as `styles.<class>`.
  Vite compiles them with Lightning CSS (`vite.config.ts`), which lowers nesting and modern CSS for the target browsers.
- Style a state through React Aria's data attribute, such as `&[data-hovered]`, `&[data-pressed]`, `&[data-focus-visible]` or `&[data-disabled]`, which behaves the same for mouse, touch and keyboard.
  React Aria's page of each component lists its attributes.
- A class is camelCase (`.iconOnly`), as `styles.iconOnly` reads it.
- A variant is a class, such as `.primary`, that sets local custom properties (`--button-bg`), which the base class reads.
  A module names its own properties after itself and never sets a token.
- Every color, space, size, radius, font and duration is a token (`var(--space-2)`); add one to `src/styles/tokens.css` when none fits.
  Only `em` (an icon's size) and `%` stay literal.
- A property is logical, such as `inline-size`, `padding-inline` or `margin-block-end`, so that it follows the writing mode.
  Scrolling is the exception: Vite's target browsers lack `overflow-block` and `overflow-inline` (Chrome 135, Safari 26), so a module writes `overflow-y` or `overflow-x` and disables `property-layout-mappings` for that line.
- Name a grid's areas in `grid-template-areas`, and set its sizes in `grid-template-rows` and `grid-template-columns`, not all in the `grid-template` shorthand: Lightning CSS renames a module's area names, but leaves a value with `var()` as it is, so the names of a shorthand with a token among its sizes no longer match the renamed `grid-area`.
- The properties follow a grouped order (position, box, text, look, motion), which `task ui:lint:fix` sorts.
- TypeScript types a module's classes as any string, so a mistyped class is `undefined` at runtime: check the stories after renaming one.

`stylelint.config.ts` checks these rules, the breakpoints below, and that a module styles only its own classes (no `:root`, `body` or `--color-canvas`); `task ui:lint` runs it.

## Tokens and global styles

`src/styles/` holds the global CSS:

- `tokens.css`: the tokens, named by role and then state, as `--color-accent-hovered`; a state is named as React Aria's attribute (`hovered`, `pressed`).
- `global.css`: the tokens, a small reset and the base of the page; `main.tsx` and `.storybook/preview.tsx` import it once.
- `media.css`: the breakpoints, as custom media queries.

What each token means and when a view or a component takes it: `ui/docs/agents/design.md`.

## Color schemes

- A color token is `light-dark(<light>, <dark>)`, in `oklch()`, so the page follows the operating system's scheme; a color that both schemes share is a single value, and one that repeats another token is `var()` of it.
  `data-color-scheme="light"` or `"dark"` on `<html>` forces one.
- `data-color-scheme="franzi"` is the pink scheme with glitter, dedicated to Franzi: it builds on the light one, and its block in `tokens.css` replaces the greys, the accent and the shadows.
  A new color token with a grey or the accent as a literal value gets its pink there too.
  Its glitter and its dedication are in `src/features/appearance/components/`.
- Lightning CSS lowers `light-dark()` to variables that it switches on `:root`.
  So a color token is defined on `:root`, and a scheme applies to the whole page, never to a part of it.
- The tests run every story in both schemes (the browser instances `storybook light` and `storybook dark` in `vitest.config.ts`), so its axe check tests the contrast of each.
  They don't run in the Franzi scheme, unless a story pins it: after a change of its colors, set `STORY_COLOR_SCHEME` to `franzi` for one instance and run `task ui:test:stories`.

## Breakpoints

Import the breakpoints at the top of the module, then use them as media queries:

```css
@import "@/styles/media.css";

.list {
  @media (--md) {
    grid-template-columns: 1fr 1fr;
  }
}
```

Lightning CSS replaces the queries when it compiles the module, so `media.css` adds no CSS, however many modules import it.

## Icons

- The icons are Tabler's, from `tabler.io/icons`: import each one from its own module, as `import IconPlus from "@tabler/icons-react/icons/IconPlus";`.
  `no-restricted-imports` rejects the package root, which makes Vite, Vitest and Storybook compile all ~6,000 icons; a type such as `TablerIcon` comes from the root with `import type`.
- A component that shows an icon takes it as a prop of type `TablerIcon` (`icon={IconPlus}`), renders it with `aria-hidden`, and sizes it in `em` in its module, so that it follows the text.
- An icon is decorative: the control carries the name, through its text or its `aria-label`.

## Stories

On top of `ui/docs/agents/stories.md`: a story for each variant and state, and a play function for each way to use the component (pointer and keyboard); the tests run each story in the dark scheme too.

## Content-Security-Policy

Styles live in CSS files: the UI's CSP (`docs/agents/ui.md`) blocks `<style>` elements and the `style` attributes of HTML.
React's `style` prop, and the positioning of React Aria's overlays, pass: they set the styles through the CSSOM.

## Locale

React Aria formats dates and numbers, and has strings of its own (a ComboBox's button, a toast region's name), in the locale of the messages: `AppProviders` wraps the app, the tests and the stories in its `I18nProvider` with paraglide's `getLocale()`.
`@react-aria/optimize-locales-plugin` in `vite.config.ts` keeps only React Aria's strings of the UI's locales (`project.inlang/settings.json`).

## Links and routes

React Aria's links (`Link`, a `MenuItem`'s or a `Tab`'s `href`) navigate through TanStack Router: `src/app/root-layout.tsx` wraps the routes in React Aria's `RouterProvider`, and types `href` as a route, which the type check checks as it checks `<Link to>`.
Outside a router, as in a story, a link is a plain `<a>`.

A route with path params takes `routeHref` (`src/utils/route-href.ts`): `routeHref("/identities/$id", { id })` checks the route and its params as `<Link to params>` does, and fills them in; its third argument is the route's search params, typed too.

Unlike TanStack's `<Link>`, a React Aria link doesn't preload its route on the user's intent by itself: spread `useRoutePreload(href)` (`src/hooks/use-route-preload.ts`) onto it, as `NavItem` and the layout's brand link do, and the router preloads it once the pointer rests on it, it's focused, or a touch starts on it.

## Overlays

A popover, a menu, a tooltip, a modal and a toast render in a portal at the end of `<body>`, which stacks them in the order they open: none sets a `z-index`.
They enter and leave on `[data-entering]` and `[data-exiting]` (`ui/docs/agents/design.md`).
