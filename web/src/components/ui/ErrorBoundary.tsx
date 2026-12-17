// SPDX-License-Identifier: Apache-2.0

import React from 'react';
import { AlertTriangle, RotateCcw, X } from 'lucide-react';

interface ErrorBoundaryProps {
  variant?: 'app' | 'window';
  title?: string;
  resetKey?: string | number | null;
  onCloseWindow?: () => void;
  children: React.ReactNode;
}

interface ErrorBoundaryState {
  hasError: boolean;
  message: string;
}

export class ErrorBoundary extends React.Component<ErrorBoundaryProps, ErrorBoundaryState> {
  constructor(props: ErrorBoundaryProps) {
    super(props);
    this.state = { hasError: false, message: '' };
  }

  static getDerivedStateFromError(error: unknown): ErrorBoundaryState {
    const msg =
      error instanceof Error && error.message
        ? error.message
        : 'Terjadi kesalahan antarmuka yang tidak terduga.';
    return { hasError: true, message: msg };
  }

  componentDidUpdate(prevProps: ErrorBoundaryProps) {
    if (this.state.hasError && prevProps.resetKey !== this.props.resetKey) {
      this.setState({ hasError: false, message: '' });
    }
  }

  private handleReset = () => {
    this.setState({ hasError: false, message: '' });
  };

  render() {
    if (!this.state.hasError) {
      return this.props.children;
    }

    const { variant = 'window', title, onCloseWindow } = this.props;
    const isApp = variant === 'app';

    return (
      <div
        role="alert"
        className={
          isApp
            ? 'min-h-screen w-full flex items-center justify-center p-6 bg-[var(--bg-app,#0d192b)] text-[var(--text-primary,#f3f5f8)]'
            : 'p-6 flex items-center justify-center min-h-[260px]'
        }
      >
        <div className="w-full max-w-md rounded-2xl border border-[var(--border-default)] bg-[var(--bg-surface)] p-5 shadow-lg space-y-4">
          <div className="flex items-start gap-3">
            <div className="w-9 h-9 rounded-xl bg-[var(--status-danger-bg)] text-[var(--status-danger)] flex items-center justify-center shrink-0">
              <AlertTriangle className="w-4.5 h-4.5" strokeWidth={1.75} />
            </div>
            <div className="min-w-0 space-y-1">
              <h2 className="text-sm font-semibold text-[var(--text-primary)] m-0">
                {title ? `Tampilan ${title} bermasalah` : 'Terjadi gangguan pada antarmuka'}
              </h2>
              <p className="text-xs text-[var(--text-secondary)] m-0 leading-relaxed break-words">
                {this.state.message}
              </p>
            </div>
          </div>

          <div className="flex items-center justify-end gap-2 pt-1">
            <button
              type="button"
              onClick={this.handleReset}
              className="kidea-btn-secondary inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium"
            >
              <RotateCcw className="w-3.5 h-3.5" strokeWidth={1.7} />
              <span>Coba Lagi</span>
            </button>

            {isApp ? (
              <button
                type="button"
                onClick={() => window.location.reload()}
                className="kidea-btn-primary inline-flex items-center gap-1.5 px-3.5 py-1.5 rounded-lg text-xs font-medium"
              >
                <span>Muat Ulang Halaman</span>
              </button>
            ) : onCloseWindow ? (
              <button
                type="button"
                onClick={onCloseWindow}
                className="kidea-btn-primary inline-flex items-center gap-1.5 px-3.5 py-1.5 rounded-lg text-xs font-medium"
              >
                <X className="w-3.5 h-3.5" strokeWidth={1.7} />
                <span>Tutup Jendela</span>
              </button>
            ) : null}
          </div>
        </div>
      </div>
    );
  }
}
