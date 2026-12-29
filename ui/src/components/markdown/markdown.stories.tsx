import { useState } from "react";
import { expect } from "storybook/test";

import preview from "#.storybook/preview";
import { Markdown } from "@/components/markdown/markdown.tsx";
import { Button } from "@/components/ui/button";
import { m } from "@/paraglide/messages.js";

const everything = `# Internal packages

Packages that the team builds for its **own** servers, *not* for customers.
See the [handbook](https://example.org/handbook) or https://example.org/status.

## Channels

- \`nightly\`, from main
  - amd64
  - arm64
- \`stable\`, from the release tags
- ~~legacy~~

1. Build
2. Publish

- [x] Sign the repository
- [ ] Remove the old one

> Ask before you publish.
>
> The team answers within a day.

\`\`\`sh
apt-get update
apt-get install pkgsilo
\`\`\`

| Package | Architecture | Size |
| :------ | :----------: | ---: |
| nginx   | amd64        | 1204 |
| curl    | arm64        |  310 |

---

### Notes

Signed since May.[^1]

[^1]: With the key of the team.`;

const meta = preview.meta({ component: Markdown, args: { text: everything } });

// Every element of GitHub Flavored Markdown.
export const Everything = meta.story({
  play: async ({ canvas, canvasElement }) => {
    await expect(canvas.getByText("own").tagName).toBe("STRONG");
    await expect(canvas.getByText("not").tagName).toBe("EM");
    await expect(canvas.getByText("legacy").tagName).toBe("DEL");
    await expect(canvas.getByText("nightly").tagName).toBe("CODE");
    await expect(canvas.getByRole("link", { name: "https://example.org/status" })).toBeVisible();
    await expect(canvasElement.querySelector("ul ul")).toBeVisible();
    await expect(canvasElement.querySelector("blockquote")).toBeVisible();
    await expect(canvas.getByRole("separator")).toBeVisible();

    const [done, open] = canvas.getAllByRole("checkbox", { name: m.markdownTask() });
    await expect(done).toBeChecked();
    await expect(open).not.toBeChecked();
    await expect(done).toBeDisabled();

    await expect(canvas.getByRole("group", { name: m.markdownCode() })).toHaveTextContent(
      "apt-get update apt-get install pkgsilo",
    );
    await expect(canvas.getByRole("columnheader", { name: "Architecture" })).toHaveStyle({
      textAlign: "center",
    });
    await expect(canvas.getByRole("cell", { name: "1204" })).toHaveStyle({ textAlign: "right" });
  },
});

// The headings start below the section's <h2>, and none is larger than it.
export const Headings = meta.story({
  args: { text: "# One\n\n## Two\n\n### Three\n\n#### Four\n\n##### Five\n\n###### Six" },
  play: async ({ canvas }) => {
    const headings = canvas.getAllByRole("heading");
    await expect(headings.map((heading) => heading.tagName)).toEqual([
      "H3",
      "H4",
      "H5",
      "H6",
      "H6",
      "H6",
    ]);
    // --font-size-lg
    for (const heading of headings) {
      await expect(Number.parseFloat(getComputedStyle(heading).fontSize)).toBeLessThanOrEqual(16);
    }
  },
});

// A single line break stays one, as in a description that was written as plain text.
export const LineBreaks = meta.story({
  args: { text: "First line\nSecond line\n\nNext paragraph" },
  play: async ({ canvasElement }) => {
    await expect(canvasElement.querySelectorAll("br")).toHaveLength(1);
    await expect(canvasElement.querySelectorAll("p")).toHaveLength(2);
  },
});

// Only two tildes strike a text through, as in the editor.
export const Tildes = meta.story({
  args: { text: "H~2~O and ~~gone~~" },
  play: async ({ canvas, canvasElement }) => {
    await expect(canvas.getByText(/H~2~O/)).toBeVisible();
    await expect(canvasElement.querySelectorAll("del")).toHaveLength(1);
  },
});

// Links open in a new tab, with formatting in them.
export const Links = meta.story({
  args: {
    text: [
      "[**bold** `code`](https://example.org/a)",
      "[mail](mailto:team@example.org)",
      "[relative](/repos/internal?arch=amd64#top)",
      "[reference][docs]",
      "www.example.org",
      "team@example.org",
      '[docs]: http://example.org/docs "The docs"',
    ].join("\n\n"),
  },
  play: async ({ canvas }) => {
    const links = canvas.getAllByRole("link");
    await expect(links.map((link) => link.getAttribute("href"))).toEqual([
      "https://example.org/a",
      "mailto:team@example.org",
      "/repos/internal?arch=amd64#top",
      "http://example.org/docs",
      "http://www.example.org",
      "mailto:team@example.org",
    ]);
    for (const link of links) {
      await expect(link).toHaveAttribute("target", "_blank");
      await expect(link).toHaveAttribute("rel", "noreferrer");
    }
    await expect(canvas.getByText("bold").tagName).toBe("STRONG");
  },
});

// Of a link with another scheme or without a URL, the text stays.
export const UnsafeLinks = meta.story({
  args: {
    text: [
      "[script](javascript:alert(1))",
      "[mixed case](JaVaScRiPt:alert(1))",
      "[tab](java&Tab;script:alert(1))",
      "[entity](javascript&colon;alert(1))",
      "[space](<&#32;javascript:alert(1)>)",
      "[data](data:text/html,hello)",
      "[chat](irc://example.org/pkgsilo)",
      "[**empty**]()",
      "![image](javascript:alert(1))",
      "![](data:image/png;base64,AAAA)",
    ].join("\n\n"),
  },
  play: async ({ canvas, canvasElement }) => {
    await expect(canvasElement.querySelector("a")).toBeNull();
    for (const text of [
      "script",
      "mixed case",
      "tab",
      "entity",
      "space",
      "data",
      "chat",
      "empty",
      "image",
      "data:image/png;base64,AAAA",
    ]) {
      await expect(canvas.getByText(text)).toBeVisible();
    }
  },
});

// A link takes the place of an image, which isn't loaded. In a link, as a badge, it's only the text.
export const Images = meta.story({
  args: {
    text: [
      "![Diagram](https://example.org/diagram.png)",
      "![](https://example.org/unnamed.png)",
      "[![Build status](https://example.org/badge.svg)](https://example.org/build)",
      "[![](https://example.org/badge.svg)](https://example.org/coverage)",
    ].join("\n\n"),
  },
  play: async ({ canvas, canvasElement }) => {
    await expect(canvasElement.querySelector("img")).toBeNull();
    const links = canvas.getAllByRole("link");
    await expect(links.map((link) => [link.textContent, link.getAttribute("href")])).toEqual([
      ["Diagram", "https://example.org/diagram.png"],
      ["https://example.org/unnamed.png", "https://example.org/unnamed.png"],
      ["Build status", "https://example.org/build"],
      ["https://example.org/badge.svg", "https://example.org/coverage"],
    ]);
  },
});

// Raw HTML shows as text, with its line breaks.
export const RawHtml = meta.story({
  args: {
    text: [
      "<script>\nalert(1)\n</script>",
      "<!-- a comment -->",
      'Press <kbd>Enter</kbd> <img src="https://example.org/pixel.png">',
      "> <b>quoted</b>",
    ].join("\n\n"),
  },
  play: async ({ canvas, canvasElement }) => {
    await expect(canvasElement.querySelector("script, kbd, img, b")).toBeNull();
    const script = canvas.getByText(/<script>/);
    await expect(script.tagName).toBe("P");
    await expect(script.querySelectorAll("br")).toHaveLength(2);
    await expect(canvas.getByText("<!-- a comment -->")).toBeVisible();
    await expect(
      canvas.getByText('Press <kbd>Enter</kbd> <img src="https://example.org/pixel.png">'),
    ).toBeVisible();
    await expect(canvas.getByText("<b>quoted</b>")).toBeVisible();
  },
});

const long = "0123456789".repeat(40);

// A wide table and a long line of code scroll in their own box, which the keyboard reaches; a long URL
// wraps.
export const Wide = meta.story({
  args: {
    text: [
      `https://example.org/${long}`,
      `\`${long}\``,
      `\`\`\`\n${long}\n\`\`\``,
      `| Checksum | Name |\n| --- | --- |\n| ${long} | nginx |`,
    ].join("\n\n"),
  },
  play: async ({ canvas, canvasElement, userEvent }) => {
    const code = canvas.getByRole("group", { name: m.markdownCode() });
    const table = canvas.getByRole("group", { name: m.markdownTable() });
    await userEvent.tab();
    await expect(canvas.getByRole("link")).toHaveFocus();
    for (const box of [code, table]) {
      await expect(box.scrollWidth).toBeGreaterThan(box.clientWidth);
      await userEvent.tab();
      await expect(box).toHaveFocus();
    }
    await expect(canvasElement.scrollWidth).toBeLessThanOrEqual(canvasElement.clientWidth);
  },
});

const footnotes = `Signiert seit Mai.[^key] Noch einmal.[^key]

[^key]: Mit dem Schlüssel des Teams.`;

// Footnotes in German: their label and the links back are translated, and their links stay in the tab.
export const Footnotes = meta.story({
  args: { text: footnotes },
  globals: { locale: "de" },
  play: async ({ canvas, canvasElement }) => {
    const label = canvas.getByRole("heading", { level: 3, name: m.markdownFootnotes() });
    await expect(label).toBeVisible();
    const [reference] = canvas.getAllByRole("link", { name: "1" });
    await expect(reference).toHaveAccessibleDescription(m.markdownFootnotes());
    await expect(
      canvas.getByRole("link", { name: m.markdownFootnoteBack({ reference: "1" }) }),
    ).toBeVisible();
    await expect(
      canvas.getByRole("link", { name: m.markdownFootnoteBack({ reference: "1-2" }) }),
    ).toBeVisible();
    for (const link of canvas.getAllByRole("link")) {
      await expect(link).not.toHaveAttribute("target");
      const target = link.getAttribute("href")?.slice(1) ?? "";
      await expect(canvasElement.querySelector(`[id="${target}"]`)).not.toBeNull();
    }
  },
});

// Shows the text, and another one after the button's press.
function ChangingMarkdown({ from, to }: { from: string; to: string }) {
  const [text, setText] = useState(from);
  return (
    <>
      <Button
        onPress={() => {
          setText(to);
        }}
      >
        {change}
      </Button>
      <Markdown text={text} />
    </>
  );
}

const change = "Change";
const tooDeep = {
  // Beyond the limit of the depth, but within those of isTooCostly(), which would come first.
  quotes: `${">".repeat(100)} deep`,
  lists: `${"- ".repeat(100)}deep`,
};

const tooCostly = `${"- ".repeat(6000)}deep`;

// A text that's nested too deeply shows as it is, and the next one is rendered again.
export const TooDeep = meta.story({
  render: () => <ChangingMarkdown from={tooDeep.quotes} to="**fixed**" />,
  play: async ({ canvas, canvasElement, userEvent }) => {
    await expect(canvas.getByText(tooDeep.quotes)).toBeVisible();
    await expect(canvasElement.querySelector("blockquote")).toBeNull();

    await userEvent.click(canvas.getByRole("button", { name: change }));
    await expect(canvas.getByText("fixed").tagName).toBe("STRONG");
  },
});

// So does one that the parser reads without an error, but that's beyond the limit.
export const TooDeepLists = meta.story({
  args: { text: tooDeep.lists },
  play: async ({ canvas, canvasElement }) => {
    await expect(canvas.getByText(tooDeep.lists)).toBeVisible();
    await expect(canvasElement.querySelector("ul")).toBeNull();
  },
});

// A text that the parser would take many seconds for shows as it is, at once.
export const TooCostly = meta.story({
  render: () => <ChangingMarkdown from={tooCostly} to="**fixed**" />,
  play: async ({ canvas, canvasElement, userEvent }) => {
    await expect(canvas.getByText(tooCostly)).toBeVisible();
    await expect(canvasElement.querySelector("ul")).toBeNull();

    await userEvent.click(canvas.getByRole("button", { name: change }));
    await expect(canvas.getByText("fixed").tagName).toBe("STRONG");
  },
});

// Lists and quotes as deep as a text for people may need are rendered.
export const Deep = meta.story({
  args: { text: `${"- ".repeat(20)}list\n\n${">".repeat(20)} quote` },
  play: async ({ canvasElement }) => {
    await expect(canvasElement.querySelectorAll("ul")).toHaveLength(20);
    await expect(canvasElement.querySelectorAll("blockquote")).toHaveLength(20);
  },
});

// An empty text renders nothing.
export const Empty = meta.story({
  args: { text: "" },
  play: async ({ canvasElement }) => {
    await expect(canvasElement).toHaveTextContent("");
  },
});
