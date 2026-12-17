// SPDX-License-Identifier: Apache-2.0
import { useLayoutEffect, useRef } from 'react';

// Conditional dialogs are unmounted before the browser can return focus on close.
export function useModalDialog(open: boolean, firstControl: string) {
  const ref = useRef<HTMLDialogElement>(null);
  useLayoutEffect(() => {
    const dialog = ref.current;
    if (!open || !dialog) return;
    const opener = document.activeElement;
    dialog.showModal();
    dialog.querySelector<HTMLElement>(firstControl)?.focus();
    return () => {
      dialog.close();
      queueMicrotask(() => {
        if (opener instanceof HTMLElement && opener.isConnected && document.activeElement === document.body) {
          opener.focus({ preventScroll: true });
        }
      });
    };
  }, [open, firstControl]);
  return ref;
}
