import { computed, Injectable, signal } from '@angular/core';
import type { RemoteEdit } from '@backend/domain';
import { Service as EditingService } from '@backend/features/editing';
import { inDesktopHost } from '@core/runtime/desktop-host';
import { onRuntimeEvent } from '@core/runtime/runtime-events';

/** Holds the remote files open for editing. */
@Injectable({ providedIn: 'root' })
export class EditsStore {
  readonly edits = signal<RemoteEdit[]>([]);
  readonly count = computed(() => this.edits().length);

  constructor() {
    void this.refresh();
    onRuntimeEvent('edits:changed', () => void this.refresh());
  }

  async refresh(): Promise<void> {
    if (inDesktopHost()) {
      this.edits.set((await EditingService.Edits()) ?? []);
    }
  }

  async edit(sessionId: string, remotePath: string): Promise<void> {
    if (inDesktopHost()) {
      await EditingService.Edit(sessionId, remotePath);
    }
  }

  async upload(editId: string): Promise<void> {
    if (inDesktopHost()) {
      await EditingService.Upload(editId);
    }
  }

  async stop(editId: string): Promise<void> {
    if (inDesktopHost()) {
      await EditingService.StopEdit(editId);
    }
  }

  ofSession(sessionId: string): RemoteEdit[] {
    return this.edits().filter((edit) => edit.sessionId === sessionId);
  }
}
