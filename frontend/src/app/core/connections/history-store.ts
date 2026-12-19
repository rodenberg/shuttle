import { Injectable, signal } from '@angular/core';
import type { HistoryEntry } from '@backend/domain';
import { Service as SessionsService } from '@backend/features/sessions';
import { inDesktopHost } from '@core/runtime/desktop-host';
import { onRuntimeEvent } from '@core/runtime/runtime-events';

/** Holds the past sessions and the last quick connections. */
@Injectable({ providedIn: 'root' })
export class HistoryStore {
  readonly sessions = signal<HistoryEntry[]>([]);
  readonly quick = signal<HistoryEntry[]>([]);

  constructor() {
    void this.refresh();
    onRuntimeEvent('history:changed', () => void this.refresh());
  }

  async refresh(): Promise<void> {
    if (!inDesktopHost()) {
      return;
    }
    const history = await SessionsService.History();
    this.sessions.set(history.sessions ?? []);
    this.quick.set(history.quick ?? []);
  }

  async clear(): Promise<void> {
    if (inDesktopHost()) {
      await SessionsService.ClearHistory();
    }
  }
}
