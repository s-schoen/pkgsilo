# Forms

How to build a form with TanStack Form and validate it with zod.

Build a form through `useAppForm` from `@/components/form/use-app-form.ts`, which binds the shared field and form components:

```tsx
const form = useAppForm({
  defaultValues: { name: "" },
  validators: { onChange: CreateGroupBody },
  onSubmit: async ({ value }) => {
    await createGroup.mutateAsync({ data: value });
  },
});

<form.AppForm>
  <form.Form>
    <form.AppField name="name">
      {(field) => <field.TextField label={m.groupName()} />}
    </form.AppField>
    <form.SubmitButton label={m.save()} />
  </form.Form>
</form.AppForm>;
```

- `form.Form` renders React Aria's `<Form>`, which submits through `form.handleSubmit()` (Enter in a field too) and stacks the fields; its `validationBehavior` is `"aria"`, so the browser's own validation never blocks a submission.
- The field components bind the fields of the UI library (`ui/docs/agents/components.md`): `TextField`, `TextArea`, `CodeEditor`, `MarkdownEditor`, `PasswordField` (strings), `Checkbox`, `Switch` (booleans), `Select` and `ComboBox`, whose field holds the id of the picked option, or `null` while there's none.
  `NumberField`'s field holds the number, or `null` while it's empty; its `minValue`, `step` and `formatOptions` keep the user from entering another one, and its schema checks it all the same.
  `CheckboxGroup`'s field holds the ids of the checked options, of the `items` it takes (`{ id, label }`), and its `onChange` replaces setting the field, for options that exclude each other; `FileField`'s holds the chosen `File`, or `null`, which its schema checks with `z.instanceof(File)`.
  React Aria has no file field: `FileField` wraps `FileTrigger`, and a test or story chooses the file with `userEvent.upload` on its hidden input, found by the label (`getByLabelText(label, { selector: "input" })`).
  `DatePicker`'s field holds the picked day, a `CalendarDate` of `@internationalized/date`, or `null`; its schema checks it with `z.instanceof(CalendarDate)`.
  `MarkdownEditor` is for a text in Markdown, as a description, and shows its own hint, so it takes no `description`.
  `CodeEditor` and `MarkdownEditor` aren't registered in `use-app-form.ts`, so that only the pages that show one load CodeMirror, with their own chunk: import it from `@/components/form/code-editor.tsx` or `@/components/form/markdown-editor.tsx` and render it as `{() => <CodeEditor … />}` in its `form.AppField`.
  Load the editor with the page when the page always shows it, as a create page does, or the policy's source: import it as usual, and the router loads the page's chunk again on "Try again".
  Load it on demand when a page or a list shows it only after a press, as an edit mode or a dialog: `const markdownEditor = onDemand(() => import("…"))` (`src/lib/on-demand.ts`), once outside the components, and an `EditorButton` (`src/components/editor-button/editor-button.tsx`) with `editor={markdownEditor}`, whose `onPress` gets the loaded module.
  Nothing else in the chunk may import the editor's file, except for its types.
  A dialog takes the loaded editor as a prop, and hides the field without it (`signing-keys-page.tsx` and its dialogs).
  The button loads the editor on the user's intent, shows its spinner for a press before that's done, and reports a failed load, which its next press tries again; buttons with the same `editor` share the load.
  Don't use `React.lazy` for either, which keeps a failed load until the user reloads the page.
  A parent adds text to such an editor or focuses it through its `ref` (`CodeEditorHandle`), as the template dialog of a new policy does: setting the field's value replaces the whole text for the editor, and undo doesn't take that back.
  It's no input, so check its text through the form's value or its content: `toHaveValue` doesn't work on it.
  `Select` and `ComboBox` take `items` and render each as a `ListBoxItem` (`@/components/ui/list-box`), as the UI library's do.
- `InlineTextField` edits a string in place, as a details page's title or a sidebar's value: the form holds the value while the user edits it, and is never submitted, since the field saves itself through its `onSave`.
  `onSave` rejects with `InlineEditError` (`@/components/ui/inline-edit`) to show a message on the field, such as a taken username; any other rejection reverts the value, so show its toast before rejecting.
  A value that can change while the page shows it, such as a resource of a collection, reaches the form's field only outside the edit mode: track it with `onEditingChange` and set the field to the latest value once the edit mode ends (`components/form/inline-text-field-form.tsx`).
- Validate with the generated zod schema of the request (`CreateGroupBody` from `src/api/gen/zod/<tag>/<tag>.zod.ts`), extended with `.extend()` or `.refine()` for the rules that the schema doesn't state.
  The schemas check the types and the required members, not the rules that only a `jsonschema` description states.
- Submit with a mutation of the API's hooks (`ui/docs/agents/api-client.md`), or with an insert or update of a collection (`ui/docs/agents/client-store.md`).
- Import zod from `zod/v4` (and its locales from `zod/v4/locales`); `no-restricted-imports` rejects `zod`.
  The generated schemas import `zod`, the same module, so they share zod's settings.
- A field shows its errors once the user has left it or submitted the form, in a `role="alert"` element that describes the input: `useFieldErrors()` (`use-field-errors.ts`) gives a field component the `isInvalid` and `errorMessage` that the UI library's fields take.
- `SubmitButton` is pending, with a spinner, while the form submits, and disabled while the form can't submit.
  A disabled submit button also stops Enter from submitting, as the browser does.
- `PageActions` is a create page's Cancel and submit button, side by side as one action of its `PageHeader`, in a form of `layout="page"`: `<form.PageActions submitLabel={m.groupCreate()} onCancel={…} />`.
- Register a new field or form component in `use-app-form.ts`, unless it brings a large library, as `CodeEditor` and `MarkdownEditor` do; it reads its field with `useFieldContext<Value>()` or its form with `useFormContext()` from `form-contexts.ts`.
  Its text props, such as `label`, are messages: add a new one to `restrictedAttributes` of `react/jsx-no-literals` (`ui/docs/agents/translations.md`).
- zod's messages, such as a schema's validation error, follow the locale: `configureZodLocale()` (`src/lib/zod-locale.ts`) sets it, and its map names a zod locale for every locale of the UI.
  `main.tsx` calls it with the browser's locale, `src/test/setup.ts` with English, and `.storybook/preview.tsx` with the toolbar's.
- A test or story finds an input by its label, and an error through zod's message for the same value (`schema.safeParse(value).error?.issues[0]?.message`), never as a literal.
