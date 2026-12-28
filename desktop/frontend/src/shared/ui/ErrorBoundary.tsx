import { Component, type ReactNode } from "react";
import { LoadError } from "./LoadError";

interface Props {
  message: string;
  children: ReactNode;
}

/** Giữ lỗi của một phần giao diện lại trong phần đó, để cả cửa sổ không trắng. "Mở lại" dựng phần đó từ đầu. */
export class ErrorBoundary extends Component<Props, { failed: boolean }> {
  override state = { failed: false };

  static getDerivedStateFromError() {
    return { failed: true };
  }

  override render() {
    if (!this.state.failed) return this.props.children;
    return (
      <div className="flex h-full">
        <LoadError message={this.props.message} retryLabel="Mở lại" onRetry={() => this.setState({ failed: false })} />
      </div>
    );
  }
}
