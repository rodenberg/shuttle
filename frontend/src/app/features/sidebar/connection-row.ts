import { Component, computed, inject, input, output, signal } from '@angular/core';
import type { Connection } from '@backend/domain';
import { connectionDetail, isPlainFTP } from '@core/connections/connections-store';
import { ContextMenuStore } from '@core/dialogs/context-menu-store';
import { SessionsStore } from '@core/sessions/sessions-store';
import { PanelsStore } from '@core/workspace/panels-store';
import { Icon } from '@shared/icon';
import { IconButton } from '@shared/icon-button';
import { connectionBadge, ProtocolBadge } from '@shared/protocol-badge';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import { ConnectionActions } from '@features/connections/connection-actions';
import { carriesConnection, CONNECTION_DRAG_TYPE, droppedConnection } from './connection-drag';

/** One saved connection of the sidebar: double-click or Enter connects. */
@Component({
  selector: 'app-connection-row',
  imports: [Icon, IconButton, ProtocolBadge, TranslatePipe],
  host: {
    role: 'button',
    tabindex: '0',
    '[attr.draggable]': 'movable()',
    '[class.open]': 'open()',
    '[class.drop-before]': 'dropBefore()',
    '[attr.aria-label]': 'connection().name',
    '(dblclick)': 'actions.connect(connection())',
    '(keydown.enter)': 'actions.connect(connection())',
    '(contextmenu)': 'menu($event)',
    '(dragstart)': 'dragStart($event)',
    '(dragover)': 'dragOver($event)',
    '(dragleave)': 'dropBefore.set(false)',
    '(drop)': 'drop($event)',
  },
  template: `
    @if (connection().color) {
      <span
        class="stripe"
        [style.background]="'var(--color-label-' + connection().color + ')'"
      ></span>
    }
    <app-protocol-badge [protocol]="badge(connection())" [insecure]="plain()" />
    <span class="text">
      <span class="name">{{ connection().name }}</span>
      <span class="detail">{{ detail() }}</span>
    </span>
    <app-icon-button
      class="star"
      icon="star"
      [class.starred]="connection().starred"
      [label]="connection().starred ? 'Remove the star' : 'Star this connection'"
      [size]="14"
      [filled]="connection().starred"
      (pressed)="actions.toggleStar(connection())"
      (dblclick)="$event.stopPropagation()"
      (keydown.enter)="$event.stopPropagation()"
    />
    @if (plain()) {
      <app-icon class="warning" name="warning" [size]="14" [attr.title]="'Not encrypted' | t" />
    } @else {
      <span
        class="dot"
        [class.connected]="connected()"
        [attr.title]="(connected() ? 'Connected' : 'Not connected') | t"
      ></span>
    }
  `,
  styleUrl: './connection-row.css',
})
export class ConnectionRow {
  protected readonly badge = connectionBadge;
  readonly connection = input.required<Connection>();
  /** Whether the row can be dragged to another place or folder. */
  readonly movable = input(true);
  /** A connection dropped on this row, to go before it. */
  readonly droppedBefore = output<string>();
  protected readonly actions = inject(ConnectionActions);
  private readonly sessions = inject(SessionsStore);
  private readonly panels = inject(PanelsStore);
  private readonly menus = inject(ContextMenuStore);
  protected readonly dropBefore = signal(false);

  protected readonly detail = computed(() => connectionDetail(this.connection()));
  protected readonly plain = computed(() => isPlainFTP(this.connection()));
  protected readonly open = computed(() =>
    this.sessions.sessions().some((session) => session.connectionId === this.connection().id),
  );
  protected readonly connected = computed(() =>
    this.sessions
      .sessions()
      .some(
        (session) => session.connectionId === this.connection().id && session.state === 'connected',
      ),
  );

  protected menu(event: MouseEvent): void {
    const connection = this.connection();
    this.menus.openAt(event, [
      { label: 'Connect', icon: 'plugs', run: () => void this.actions.connect(connection) },
      {
        label: 'Connect in a new tab',
        icon: 'plus',
        run: () => void this.actions.connect(connection, true),
      },
      {},
      {
        label: 'Edit',
        icon: 'edit',
        run: () => this.panels.openEditor({ connectionId: connection.id }),
      },
      {
        label: connection.starred ? 'Remove the star' : 'Star',
        icon: 'star',
        run: () => void this.actions.toggleStar(connection),
      },
      { label: 'Duplicate', icon: 'copy', run: () => void this.actions.duplicate(connection) },
      { label: 'Copy address', icon: 'link', run: () => void this.actions.copyAddress(connection) },
      {},
      {
        label: 'Delete',
        icon: 'trash',
        tone: 'danger',
        run: () => void this.actions.delete(connection),
      },
    ]);
  }

  protected dragStart(event: DragEvent): void {
    event.dataTransfer?.setData(CONNECTION_DRAG_TYPE, this.connection().id);
    if (event.dataTransfer) {
      event.dataTransfer.effectAllowed = 'move';
    }
  }

  protected dragOver(event: DragEvent): void {
    if (this.movable() && carriesConnection(event)) {
      event.preventDefault();
      event.stopPropagation();
      this.dropBefore.set(true);
    }
  }

  protected drop(event: DragEvent): void {
    this.dropBefore.set(false);
    const identifier = droppedConnection(event);
    if (identifier && identifier !== this.connection().id) {
      event.preventDefault();
      event.stopPropagation();
      this.droppedBefore.emit(identifier);
    }
  }
}
