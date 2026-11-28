import { Component, type ErrorInfo, type ReactNode } from "react";

/** Keeps a failing widget (e.g. a canvas that cannot be created) from taking the page down. */
export class Boundary extends Component<{ fallback: (e: Error) => ReactNode; children: ReactNode }, { error?: Error }> {
  state: { error?: Error } = {};
  static getDerivedStateFromError(error: Error) {
    return { error };
  }
  componentDidCatch(error: Error, info: ErrorInfo) {
    console.warn("widget failed", error.message, info.componentStack?.split("\n")[1]?.trim());
  }
  render() {
    return this.state.error ? this.props.fallback(this.state.error) : this.props.children;
  }
}
