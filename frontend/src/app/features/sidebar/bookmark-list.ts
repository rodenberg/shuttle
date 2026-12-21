import { Component, computed, inject } from '@angular/core';
import type { Bookmark, Connection } from '@backend/domain';
import { BookmarksStore } from '@core/connections/bookmarks-store';
import { ConnectionsStore } from '@core/connections/connections-store';
import { ContextMenuStore } from '@core/dialogs/context-menu-store';
import { ToastStore } from '@core/notifications/toast-store';
import { SessionsStore } from '@core/sessions/sessions-store';
import { EmptyState } from '@shared/empty-state';
import { Icon } from '@shared/icon';
import { connectionBadge, ProtocolBadge } from '@shared/protocol-badge';
import { TranslatePipe } from '@shared/i18n/translate-pipe';

import { ConnectionRow } from './connection-row';

interface BookmarkGroup {
  connection: Connection | undefined;
  bookmarks: Bookmark[];
}

/** The Bookmarks view: starred connections, then saved folders grouped by connection. Opening one connects if needed. */
@Component({
  selector: 'app-bookmark-list',
  imports: [ConnectionRow, EmptyState, Icon, ProtocolBadge, TranslatePipe],
  template: `
    @if (starred().length > 0) {
      <section class="card">
        <header>
          <app-icon name="star" [size]="14" [filled]="true" />
          <span>{{ 'Starred connections' | t }}</span>
        </header>
        @for (connection of starred(); track connection.id) {
          <app-connection-row [connection]="connection" [movable]="false" />
        }
      </section>
    }
    @for (group of groups(); track group.connection?.id ?? 'local') {
      <section class="card">
        <header>
          @if (group.connection; as connection) {
            <app-protocol-badge
              [protocol]="badge(connection)"
              [insecure]="connection.ftp?.encryption === 'none'"
              [compact]="true"
            />
            <span>{{ connection.name }}</span>
          } @else {
            <app-icon name="laptop" [size]="14" />
            <span>{{ 'This computer' | t }}</span>
          }
        </header>
        @for (bookmark of group.bookmarks; track bookmark.id) {
          <button
            type="button"
            class="row"
            (click)="open(bookmark)"
            (contextmenu)="menu($event, bookmark)"
          >
            <app-icon name="star" [size]="14" />
            <span class="text">
              <span class="name">{{ bookmark.name }}</span>
              <span class="path">{{ bookmark.path }}</span>
            </span>
          </button>
        }
      </section>
    }
    @if (starred().length === 0 && groups().length === 0) {
      <app-empty-state
        icon="star"
        title="No bookmarks yet."
        description="Star a connection in the list or on its tab, or a folder in its pane header, to keep it here."
      />
    }
  `,
  styleUrl: './sidebar-lists.css',
})
export class BookmarkList {
  protected readonly badge = connectionBadge;
  private readonly store = inject(BookmarksStore);
  private readonly connections = inject(ConnectionsStore);
  private readonly sessions = inject(SessionsStore);
  private readonly menus = inject(ContextMenuStore);
  private readonly toasts = inject(ToastStore);

  protected readonly starred = this.connections.starred;
  protected readonly groups = computed<BookmarkGroup[]>(() => {
    const byConnection = new Map<string, Bookmark[]>();
    for (const bookmark of this.store.bookmarks()) {
      byConnection.set(bookmark.connectionId, [
        ...(byConnection.get(bookmark.connectionId) ?? []),
        bookmark,
      ]);
    }
    return [...byConnection.entries()].map(([connectionId, bookmarks]) => ({
      connection: connectionId ? this.connections.byId(connectionId) : undefined,
      bookmarks,
    }));
  });

  protected async open(bookmark: Bookmark): Promise<void> {
    try {
      if (!bookmark.connectionId) {
        const session = this.sessions.selected();
        if (session) {
          this.sessions.setPaths(session.id, bookmark.path, session.remotePath);
        }
        return;
      }
      const session = await this.sessions.open(bookmark.connectionId);
      const current =
        this.sessions.sessions().find((candidate) => candidate.id === session.id) ?? session;
      this.sessions.setPaths(session.id, current.localPath, bookmark.path);
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }

  protected menu(event: MouseEvent, bookmark: Bookmark): void {
    this.menus.openAt(event, [
      { label: 'Open', icon: 'folderOpen', run: () => void this.open(bookmark) },
      {
        label: 'Copy path',
        icon: 'copy',
        run: () => void navigator.clipboard.writeText(bookmark.path),
      },
      {},
      {
        label: 'Remove',
        icon: 'trash',
        tone: 'danger',
        run: () => void this.store.remove(bookmark.id),
      },
    ]);
  }
}
