import { expect, it } from "vitest";

import { isTooCostly } from "@/components/markdown/is-too-costly.ts";

it.each([
  ["an empty text", ""],
  [
    "a long description",
    "Some **bold** words, `code` and a [link](https://example.org).\n\n".repeat(500),
  ],
  ["a long list", "- [ ] a task_with_underscores\n".repeat(1000)],
  ["a wide table", `${"| a ".repeat(200)}|\n${"| - ".repeat(200)}|\n`],
  ["a rule of single dashes", "- ".repeat(60)],
  ["100 quotes in each other", `${">".repeat(100)} deep`],
])("lets %s be rendered", (_, text) => {
  expect(isTooCostly(text)).toBe(false);
});

it.each([
  ["a very long text", "a".repeat(50_001)],
  ["very many lines", "a\n=\n".repeat(2500)],
  ["very many lines that end as in Windows", "a\r\n".repeat(5000)],
  ["lists in each other", `${"- ".repeat(101)}deep`],
  ["numbered lists in each other", `${"1. ".repeat(101)}deep`],
  ["quotes and lists in each other, on a later line", `text\n\n  ${"> - ".repeat(51)}deep`],
  ["many lines of nested quotes", `${">".repeat(50)}a\n\n`.repeat(101)],
  ["marks that may emphasize", "*a_ ".repeat(2001)],
  ["brackets that may be links", "](".repeat(4001)],
])("finds %s too costly", (_, text) => {
  expect(isTooCostly(text)).toBe(true);
});
