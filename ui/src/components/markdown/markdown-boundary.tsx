import { Component } from "react";

import type { ReactNode } from "react";

type MarkdownBoundaryProps = {
  // What shows instead of the children once they fail to render.
  fallback: ReactNode;
  children: ReactNode;
};

// Shows the fallback when its children throw while they render, which would replace the whole page with the
// route's error otherwise. Give it the text as its key, so that another text renders again. A class, since
// React has no hook for this.
export class MarkdownBoundary extends Component<MarkdownBoundaryProps, { hasFailed: boolean }> {
  override state = { hasFailed: false };

  static getDerivedStateFromError() {
    return { hasFailed: true };
  }

  override render() {
    return this.state.hasFailed ? this.props.fallback : this.props.children;
  }
}
