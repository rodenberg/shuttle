import { Injectable, signal } from '@angular/core';
import { Service as SessionsService, type Preferences } from '@backend/features/sessions';
import { inDesktopHost } from '@core/runtime/desktop-host';
import type { SizeUnits } from '@shared/format';

const DEFAULTS: Preferences = {
  restoreTabs: true,
  timeoutSeconds: 30,
  keepAliveSeconds: 30,
  reconnectAttempts: 3,
  proxy: { kind: 'none', host: '', port: 0, user: '' },
  writeLogsToFile: false,
  doubleClickAction: 'transfer',
  sizeUnits: 'decimal',
  showHidden: false,
  foldersFirst: true,
};

/**
 * The settings of sessions, the network and browsing, read from and written
 * to the backend. Every change applies at once.
 */
@Injectable({ providedIn: 'root' })
export class SessionPreferencesStore {
  readonly values = signal<Preferences>(DEFAULTS);

  constructor() {
    void this.refresh();
  }

  async refresh(): Promise<void> {
    if (inDesktopHost()) {
      this.values.set(await SessionsService.Preferences());
    }
  }

  sizeUnits(): SizeUnits {
    return this.values().sizeUnits === 'binary' ? 'binary' : 'decimal';
  }

  async change(partial: Partial<Preferences>): Promise<void> {
    const next = { ...this.values(), ...partial };
    this.values.set(next);
    if (inDesktopHost()) {
      await SessionsService.SetPreferences(next);
    }
  }
}
