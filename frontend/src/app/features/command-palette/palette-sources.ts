import { inject, Injectable } from '@angular/core';
import type { Connection, Session } from '@backend/domain';
import { BookmarksStore } from '@core/connections/bookmarks-store';
import {
  connectionDetail,
  ConnectionsStore,
  isPlainFTP,
} from '@core/connections/connections-store';
import { ToastStore } from '@core/notifications/toast-store';
import { SessionsStore } from '@core/sessions/sessions-store';
import { CommandRegistry } from '@core/shortcuts/command-registry';
import type { PaletteTab } from '@core/workspace/panels-store';
import { connectionBadge } from '@shared/protocol-badge';
import type { PaletteEntry } from './palette-entries';

/** Builds the entries of each tab of the palette from the stores. */
@Injectable({ providedIn: 'root' })
export class PaletteSources {
  private readonly connections = inject(ConnectionsStore);
  private readonly bookmarks = inject(BookmarksStore);
  private readonly sessions = inject(SessionsStore);
  private readonly commands = inject(CommandRegistry);
  private readonly toasts = inject(ToastStore);

  /** The entries of each tab but "all". Read inside a computed, so it tracks the stores. */
  entries(): Record<Exclude<PaletteTab, 'all'>, PaletteEntry[]> {
    return {
      connections: this.connections
        .connections()
        .map((connection) => this.connectionEntry(connection)),
      bookmarks: this.bookmarkEntries(),
      commands: this.commands.withAvailability().map(({ command, available, reason }) => ({
        identifier: `command:${command.identifier}`,
        title: command.title,
        detail: command.group,
        group: command.group,
        icon: command.icon,
        shortcut: command.shortcut,
        unavailable: available ? undefined : (reason ?? 'Not available now'),
        run: command.run,
      })),
      folders: this.sessions.sessions().flatMap((session) => this.folderEntries(session)),
    };
  }

  private connectionEntry(connection: Connection): PaletteEntry {
    const folder = this.connections
      .folders()
      .find((candidate) => candidate.id === connection.folderId);
    return {
      identifier: `connection:${connection.id}`,
      title: connection.name,
      detail: [connectionDetail(connection), folder?.name].filter(Boolean).join(' · '),
      group: 'Connections',
      protocol: { name: connectionBadge(connection), insecure: isPlainFTP(connection) },
      run: () => void this.open(connection.id, false),
      runAlternative: () => void this.open(connection.id, true),
    };
  }

  private bookmarkEntries(): PaletteEntry[] {
    return this.bookmarks.bookmarks().map((bookmark) => {
      const connection = this.connections.byId(bookmark.connectionId);
      return {
        identifier: `bookmark:${bookmark.id}`,
        title: bookmark.name,
        detail: `${connection?.name ?? 'This computer'} · ${bookmark.path}`,
        group: 'Bookmarks',
        icon: 'star' as const,
        run: () => void this.openBookmark(bookmark.connectionId, bookmark.path),
      };
    });
  }

  private folderEntries(session: Session): PaletteEntry[] {
    const entries: PaletteEntry[] = [];
    if (session.remotePath) {
      entries.push({
        identifier: `folder:${session.id}:remote`,
        title: session.remotePath,
        detail: `${session.name} · remote`,
        group: 'Open folders',
        icon: session.protocol === 's3' ? 'cloud' : 'server',
        run: () => this.sessions.select(session.id),
      });
    }
    if (session.localPath && !session.localHidden) {
      entries.push({
        identifier: `folder:${session.id}:local`,
        title: session.localPath,
        detail: `${session.name} · local`,
        group: 'Open folders',
        icon: 'laptop',
        run: () => this.sessions.select(session.id),
      });
    }
    return entries;
  }

  private async open(connectionId: string, inNewTab: boolean): Promise<void> {
    try {
      await this.sessions.open(connectionId, inNewTab);
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }

  /** Connects if needed and goes to the folder; a local bookmark opens in the selected tab. */
  private async openBookmark(connectionId: string, path: string): Promise<void> {
    try {
      if (!connectionId) {
        const selected = this.sessions.selected();
        if (selected) {
          this.sessions.setPaths(selected.id, path, selected.remotePath);
        }
        return;
      }
      const session = await this.sessions.open(connectionId);
      const current =
        this.sessions.sessions().find((candidate) => candidate.id === session.id) ?? session;
      this.sessions.setPaths(session.id, current.localPath, path);
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }
}
