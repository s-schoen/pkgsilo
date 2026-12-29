import { createContext, use } from "react";
import ReactMarkdown from "react-markdown";
import remarkBreaks from "remark-breaks";
import remarkGfm from "remark-gfm";

import { isTooCostly } from "@/components/markdown/is-too-costly.ts";
import { MarkdownBoundary } from "@/components/markdown/markdown-boundary.tsx";
import { remarkHtmlAsText } from "@/components/markdown/remark-html-as-text.ts";
import { remarkLimitDepth } from "@/components/markdown/remark-limit-depth.ts";
import { m } from "@/paraglide/messages.js";

import type { ComponentProps, ReactNode } from "react";
import type { Components, ExtraProps, Options } from "react-markdown";

import styles from "@/components/markdown/markdown.module.css";

type MarkdownProps = {
  // The text in Markdown, as a user wrote it.
  text: string;
};

// Whether what renders is inside a link, which can't hold another one.
const InsideLinkContext = createContext(false);

// Whether a URL of the text may be a link: http, https, mailto, or a relative one, which has no scheme. An
// empty one would link to the page itself.
function isLinkUrl(url: string | undefined): url is string {
  return (
    url !== undefined && url !== "" && (/^(?:https?|mailto):/i.test(url) || !/^[^/?#]*:/.test(url))
  );
}

// A link of the text. It's a plain <a>, not the Link of the UI library, which would read a relative URL
// as a route of the app.
function TextLink({
  href,
  title,
  children,
}: {
  href?: string;
  title?: string;
  children: ReactNode;
}) {
  const insideLink = use(InsideLinkContext);
  if (insideLink || !isLinkUrl(href)) {
    return children;
  }
  return (
    <a className={styles.link} href={href} title={title} target="_blank" rel="noreferrer">
      <InsideLinkContext value={true}>{children}</InsideLinkContext>
    </a>
  );
}

// A link of the text, or one between a footnote and its reference, which stays in the tab.
function MarkdownLink({ node, children, ...props }: ComponentProps<"a"> & ExtraProps) {
  const insideLink = use(InsideLinkContext);
  const { dataFootnoteRef, dataFootnoteBackref } = node?.properties ?? {};
  if (dataFootnoteRef === undefined && dataFootnoteBackref === undefined) {
    return (
      <TextLink href={props.href} title={props.title}>
        {children}
      </TextLink>
    );
  }
  if (insideLink) {
    return children;
  }
  return (
    <a {...props} className={styles.link}>
      {children}
    </a>
  );
}

// A heading of the text, or the label of the footnotes, whose id their references name.
function heading(Level: "h3" | "h4" | "h5" | "h6") {
  return function MarkdownHeading({ id, children }: ComponentProps<"h1">) {
    return <Level id={id}>{children}</Level>;
  };
}

const components: Components = {
  // Below the page's <h1> and the section's <h2>.
  h1: heading("h3"),
  h2: heading("h4"),
  h3: heading("h5"),
  h4: heading("h6"),
  h5: heading("h6"),
  h6: heading("h6"),
  a: MarkdownLink,
  // A link in place of the image, which the browser would request from another server.
  img: ({ src, alt, title }) => {
    const url = typeof src === "string" ? src : undefined;
    return (
      <TextLink href={url} title={title}>
        {alt || url}
      </TextLink>
    );
  },
  // The boxes scroll, so the keyboard needs to reach them (axe's scrollable-region-focusable). They're
  // groups and not regions, which are landmarks and need names that differ; a <fieldset> is for a form.
  table: ({ children }) => (
    // oxlint-disable-next-line jsx-a11y/no-noninteractive-tabindex, jsx-a11y/prefer-tag-over-role -- see above
    <div className={styles.tableBox} role="group" aria-label={m.markdownTable()} tabIndex={0}>
      <table>{children}</table>
    </div>
  ),
  pre: ({ children }) => (
    // oxlint-disable-next-line jsx-a11y/no-noninteractive-tabindex, jsx-a11y/prefer-tag-over-role -- see above
    <pre role="group" aria-label={m.markdownCode()} tabIndex={0}>
      {children}
    </pre>
  ),
  // The checkbox of a task, the only input there is.
  input: ({ checked }) => (
    <input type="checkbox" checked={checked} disabled aria-label={m.markdownTask()} />
  ),
};

const remarkPlugins: Options["remarkPlugins"] = [
  remarkLimitDepth,
  // Only ~~text~~ is struck through, as in the MarkdownEditor: H~2~O stays as it is.
  [remarkGfm, { singleTilde: false }],
  remarkHtmlAsText,
  // A single line break stays one, as in GitHub's comments.
  remarkBreaks,
];

// A text in GitHub Flavored Markdown, such as a description, below a section's <h2>: # is an <h3>. It
// renders React elements, never a string of HTML, shows raw HTML as text and loads no image. The ids of the
// footnotes are fixed, so a page shows only one text.
//
// A text that would freeze the page while it's parsed, or that can't be rendered, since it's nested too
// deeply, shows as it is, until it changes.
export function Markdown({ text }: MarkdownProps) {
  const raw = <p className={styles.raw}>{text}</p>;
  if (isTooCostly(text)) {
    return raw;
  }
  return (
    <MarkdownBoundary key={text} fallback={raw}>
      <div className={styles.markdown}>
        <ReactMarkdown
          components={components}
          remarkPlugins={remarkPlugins}
          remarkRehypeOptions={{
            footnoteLabel: m.markdownFootnotes(),
            // Before the components above make an <h3> of it.
            footnoteLabelTagName: "h1",
            // Visible: the default is a class for screen readers only.
            footnoteLabelProperties: {},
            // The default, ↩, is an emoji in some fonts.
            footnoteBackContent: (_, count) => (count > 1 ? `↑${count}` : "↑"),
            footnoteBackLabel: (index, count) =>
              m.markdownFootnoteBack({
                reference: count > 1 ? `${index + 1}-${count}` : `${index + 1}`,
              }),
          }}
          // The components above check the URLs. The default would empty an unsafe one.
          urlTransform={(url) => url}
        >
          {text}
        </ReactMarkdown>
      </div>
    </MarkdownBoundary>
  );
}
