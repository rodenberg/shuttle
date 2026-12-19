import { computed, Injectable, signal } from '@angular/core';
import type { OperationProgressEvent } from '@backend/domain';
import { Service as SessionsService } from '@backend/features/sessions';
import { ToastStore } from '@core/notifications/toast-store';
import { inDesktopHost } from '@core/runtime/desktop-host';
import { onRuntimeEvent } from '@core/runtime/runtime-events';
import { inject } from '@angular/core';

/**
 * Holds the long operations running in the background: recursive deletes,
 * S3 prefix renames, comparisons. The status bar shows them.
 */
@Injectable({ providedIn: 'root' })
export class OperationsStore {
  private readonly toasts = inject(ToastStore);
  readonly operations = signal<OperationProgressEvent[]>([]);
  readonly running = computed(() => this.operations().filter((operation) => !operation.finished));

  constructor() {
    onRuntimeEvent<OperationProgressEvent>('operation:progress', (event) => {
      if (event.finished) {
        this.operations.update((operations) =>
          operations.filter((operation) => operation.operationId !== event.operationId),
        );
        if (event.failure) {
          this.toasts.show(`${event.title}: ${event.failure}`, 'error');
        }
        return;
      }
      this.operations.update((operations) => {
        const others = operations.filter(
          (operation) => operation.operationId !== event.operationId,
        );
        return [...others, event];
      });
    });
  }

  async cancel(operationId: string): Promise<void> {
    if (inDesktopHost()) {
      await SessionsService.CancelOperation(operationId);
    }
  }
}
