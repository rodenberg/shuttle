import { Component, computed, inject, signal } from '@angular/core';
import type { HistoryEntry } from '@backend/domain';
import { Service as ImportersService, type Discovery } from '@backend/features/importers';
import { ConnectionsStore } from '@core/connections/connections-store';
import { HistoryStore } from '@core/connections/history-store';
import { ToastStore } from '@core/notifications/toast-store';
import { inDesktopHost } from '@core/runtime/desktop-host';
import { SessionsStore } from '@core/sessions/sessions-store';
import { PanelsStore } from '@core/workspace/panels-store';
import { formatDate } from '@shared/format';
import { Icon } from '@shared/icon';
import { KeyboardHint } from '@shared/keyboard-hint';
import { addressBadge, ProtocolBadge } from '@shared/protocol-badge';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import { QuickConnectBar } from '@features/connections/quick-connect-bar';

const RECENT_COUNT = 5;

/** The main area when no session is open: quick connect and ways to start. */
@Component({
  selector: 'app-welcome',
  imports: [Icon, KeyboardHint, ProtocolBadge, TranslatePipe, QuickConnectBar],
  templateUrl: './welcome.html',
  styleUrl: './welcome.css',
})
export class Welcome {
  protected readonly badge = addressBadge;
  protected readonly panels = inject(PanelsStore);
  private readonly connections = inject(ConnectionsStore);
  private readonly history = inject(HistoryStore);
  private readonly sessions = inject(SessionsStore);
  private readonly toasts = inject(ToastStore);
  protected readonly discoveries = signal<Discovery[]>([]);

  protected readonly profiles = computed(() => this.connections.awsProfiles());
  protected readonly importCount = computed(() =>
    this.discoveries().reduce((total, discovery) => total + discovery.count, 0),
  );
  protected readonly importText = computed(() => {
    const found = this.discoveries().filter((discovery) => discovery.count > 0);
    if (found.length === 0) {
      return 'Drop a FileZilla sitemanager.xml, a Cyberduck bookmark or an export of Shuttle.';
    }
    return `Found on this computer: ${found.map((discovery) => `${discovery.count} ${discovery.label}`).join(', ')}.`;
  });
  protected readonly profileText = computed(() => {
    const names = this.profiles().map((profile) => profile.name);
    if (names.length === 0) {
      return 'No profile found in ~/.aws/config. Profiles show here once the AWS CLI is set up.';
    }
    return `${names.length} ${names.length === 1 ? 'profile' : 'profiles'} in ~/.aws/config: ${names.join(', ')}. Nothing is copied: the profile is read at connect.`;
  });
  /** The last distinct connections, newest first. */
  protected readonly recent = computed(() => {
    const seen = new Set<string>();
    const recent: HistoryEntry[] = [];
    for (const entry of this.history.sessions()) {
      const key = entry.connectionId || entry.address;
      if (!seen.has(key) && recent.length < RECENT_COUNT) {
        seen.add(key);
        recent.push(entry);
      }
    }
    return recent;
  });

  constructor() {
    void this.connections.loadEditorData();
    void this.discover();
  }

  protected date(value: string): string {
    return formatDate(value);
  }

  protected chooseProfile(event: MouseEvent): void {
    const profile = this.profiles()[0]?.name;
    event.stopPropagation();
    this.panels.openEditor({ protocol: 's3', profile });
  }

  protected async open(entry: HistoryEntry): Promise<void> {
    try {
      if (entry.connectionId) {
        await this.sessions.open(entry.connectionId);
      } else {
        await this.sessions.openQuick({
          address: entry.address,
          protocol: entry.protocol,
          port: 0,
          accessKeyId: '',
          secret: '',
        });
      }
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }

  private async discover(): Promise<void> {
    if (inDesktopHost()) {
      this.discoveries.set((await ImportersService.Discover()) ?? []);
    }
  }
}
