import { Component, inject } from '@angular/core';
import type { Connection } from '@backend/domain';
import { ConnectionsStore, isPlainFTP } from '@core/connections/connections-store';
import { SessionsStore } from '@core/sessions/sessions-store';
import { PanelsStore } from '@core/workspace/panels-store';
import { IconButton } from '@shared/icon-button';
import { connectionBadge, ProtocolBadge } from '@shared/protocol-badge';
import { ConnectionActions } from '@features/connections/connection-actions';

/** The sidebar collapsed to 56 px: a protocol badge per connection, with its state dot. */
@Component({
  selector: 'app-compact-sidebar',
  imports: [IconButton, ProtocolBadge],
  template: `
    <app-icon-button
      icon="sidebar"
      label="Expand the sidebar"
      (pressed)="panels.toggleCompactSidebar()"
    />
    <app-icon-button icon="plus" label="New connection" (pressed)="panels.openEditor()" />
    <div class="list">
      @for (connection of store.connections(); track connection.id) {
        <button
          type="button"
          class="item"
          [title]="connection.name"
          (click)="actions.connect(connection)"
        >
          <app-protocol-badge
            [protocol]="badge(connection)"
            [insecure]="plain(connection)"
            [compact]="true"
          />
          <span class="dot" [class.connected]="connected(connection)"></span>
        </button>
      }
    </div>
    <app-icon-button
      icon="lightning"
      label="Quick connect"
      (pressed)="panels.toggleCompactSidebar(); panels.quickConnectOpen.set(true)"
    />
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      align-items: center;
      gap: var(--space-3);
      /* Centers the first button on the session tabs. */
      padding: calc((var(--tab-bar-height) - 26px) / 2) 0 var(--space-4);
    }
    .list {
      display: flex;
      flex: 1;
      flex-direction: column;
      gap: var(--space-3);
      overflow-y: auto;
    }
    .item {
      position: relative;
      padding: var(--space-2);
      border: 0;
      border-radius: var(--radius-md);
      background: none;
      cursor: pointer;
    }
    .item:hover {
      background: var(--color-hover);
    }
    .dot {
      position: absolute;
      right: 0;
      bottom: 0;
      width: 7px;
      height: 7px;
      border: 1px solid var(--color-window);
      border-radius: 50%;
      background: var(--color-status-idle);
    }
    .dot.connected {
      background: var(--color-success);
    }
  `,
})
export class CompactSidebar {
  protected readonly badge = connectionBadge;
  protected readonly store = inject(ConnectionsStore);
  protected readonly panels = inject(PanelsStore);
  protected readonly actions = inject(ConnectionActions);
  private readonly sessions = inject(SessionsStore);
  protected readonly plain = isPlainFTP;

  protected connected(connection: Connection): boolean {
    return this.sessions
      .sessions()
      .some((session) => session.connectionId === connection.id && session.state === 'connected');
  }
}
