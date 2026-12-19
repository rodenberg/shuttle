import { Component, computed, inject, input, signal } from '@angular/core';
import { ConnectionsStore, type FolderGroup } from '@core/connections/connections-store';
import { ContextMenuStore } from '@core/dialogs/context-menu-store';
import { Icon } from '@shared/icon';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import { ConnectionActions } from '@features/connections/connection-actions';
import { carriesConnection, droppedConnection } from './connection-drag';
import { ConnectionRow } from './connection-row';

/**
 * A rounded card of the sidebar: a folder header that collapses, and its
 * connections. Dropping a connection on it moves the connection in.
 */
@Component({
  selector: 'app-connection-folder',
  imports: [Icon, TranslatePipe, ConnectionRow],
  host: {
    '[class.drop-target]': 'dropTarget()',
    '(dragover)': 'dragOver($event)',
    '(dragleave)': 'dropTarget.set(false)',
    '(drop)': 'drop($event)',
  },
  template: `
    <button
      type="button"
      class="header"
      [attr.aria-expanded]="!collapsed()"
      (click)="toggle()"
      (contextmenu)="menu($event)"
    >
      <app-icon [name]="collapsed() ? 'chevronRight' : 'chevronDown'" [size]="12" />
      <span class="name">{{ group().folder?.name ?? 'Other connections' | t }}</span>
      <span class="count">{{ group().connections.length }}</span>
    </button>
    @if (!collapsed()) {
      <div class="rows">
        @for (connection of group().connections; track connection.id; let position = $index) {
          <app-connection-row [connection]="connection" (droppedBefore)="move($event, position)" />
        } @empty {
          <p class="empty">{{ 'Drag connections here' | t }}</p>
        }
      </div>
    }
  `,
  styleUrl: './connection-folder.css',
})
export class ConnectionFolder {
  readonly group = input.required<FolderGroup>();
  private readonly store = inject(ConnectionsStore);
  private readonly menus = inject(ContextMenuStore);
  private readonly actions = inject(ConnectionActions);
  protected readonly dropTarget = signal(false);
  /** While filtering, every card shows its matches. */
  protected readonly collapsed = computed(
    () => !!this.group().folder?.collapsed && !this.store.filter().trim(),
  );

  protected toggle(): void {
    const folder = this.group().folder;
    if (folder) {
      void this.store.setCollapsed(folder, !folder.collapsed);
    }
  }

  protected menu(event: MouseEvent): void {
    const folder = this.group().folder;
    if (!folder) {
      return;
    }
    this.menus.openAt(event, [
      { label: 'Rename', icon: 'edit', run: () => void this.actions.renameFolder(folder) },
      { label: 'New folder', icon: 'folderPlus', run: () => void this.actions.newFolder() },
      {},
      {
        label: 'Delete',
        icon: 'trash',
        tone: 'danger',
        run: () => void this.actions.deleteFolder(folder, this.group().connections.length),
      },
    ]);
  }

  protected dragOver(event: DragEvent): void {
    if (carriesConnection(event)) {
      event.preventDefault();
      this.dropTarget.set(true);
    }
  }

  protected drop(event: DragEvent): void {
    this.dropTarget.set(false);
    const identifier = droppedConnection(event);
    if (identifier) {
      event.preventDefault();
      this.move(identifier, this.group().connections.length);
    }
  }

  protected move(connectionId: string, position: number): void {
    const current = this.group().connections.findIndex(
      (connection) => connection.id === connectionId,
    );
    const target = current >= 0 && current < position ? position - 1 : position;
    void this.store.move(connectionId, this.group().folder?.id ?? '', target);
  }
}
