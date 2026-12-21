import { Component, inject } from '@angular/core';
import { ApplicationService } from '@backend/app';
import type { Connection } from '@backend/domain';
import { Service as ConnectionsService } from '@backend/features/connections';
import { Service as TransfersService } from '@backend/features/transfers';
import {
  connectionDetail,
  ConnectionsStore,
  isPlainFTP,
} from '@core/connections/connections-store';
import { ConfirmationStore } from '@core/dialogs/confirmation-store';
import { ToastStore } from '@core/notifications/toast-store';
import { inDesktopHost } from '@core/runtime/desktop-host';
import { PanelsStore } from '@core/workspace/panels-store';
import { formatDate, isSetTime } from '@shared/format';
import { IconButton } from '@shared/icon-button';
import { connectionBadge, ProtocolBadge } from '@shared/protocol-badge';
import { TranslatePipe } from '@shared/i18n/translate-pipe';

const EXPORT_FILE_NAME = 'shuttle-connections.json';

/** The saved connections as a table, a second way in beside the sidebar. */
@Component({
  selector: 'app-connection-settings',
  imports: [TranslatePipe, IconButton, ProtocolBadge],
  template: `
    <div class="actions">
      <button type="button" class="button primary" (click)="panels.openEditor({})">
        {{ 'New connection' | t }}
      </button>
      <button type="button" class="button" (click)="panels.importOpen.set(true)">
        {{ 'Import…' | t }}
      </button>
      <button type="button" class="button" (click)="export()">{{ 'Export…' | t }}</button>
      <span class="hint">{{ 'The export holds no secrets' | t }}</span>
    </div>
    <div class="card">
      <table>
        <thead>
          <tr>
            <th>{{ 'Name' | t }}</th>
            <th>{{ 'Protocol' | t }}</th>
            <th>{{ 'Address' | t }}</th>
            <th>{{ 'Last connected' | t }}</th>
            <th></th>
          </tr>
        </thead>
        <tbody>
          @for (connection of store.connections(); track connection.id) {
            <tr (dblclick)="panels.openEditor({ connectionId: connection.id })">
              <td class="name">{{ connection.name }}</td>
              <td>
                <app-protocol-badge [protocol]="badge(connection)" [insecure]="plain(connection)" />
              </td>
              <td class="monospace">{{ detail(connection) }}</td>
              <td>{{ lastConnected(connection) }}</td>
              <td class="buttons">
                <app-icon-button
                  icon="edit"
                  label="Edit"
                  [size]="14"
                  (pressed)="panels.openEditor({ connectionId: connection.id })"
                />
                <app-icon-button
                  icon="trash"
                  label="Delete"
                  [size]="14"
                  (pressed)="remove(connection)"
                />
              </td>
            </tr>
          } @empty {
            <tr>
              <td class="empty" colspan="5">{{ 'No connections yet.' | t }}</td>
            </tr>
          }
        </tbody>
      </table>
    </div>
  `,
  styleUrls: ['./settings-section.css', './settings-card.css'],
  styles: `
    .actions {
      display: flex;
      align-items: center;
      gap: var(--space-4);
    }
    .hint {
      color: var(--color-text-subtle);
      font-size: var(--text-sm);
    }
    table {
      width: 100%;
      border-collapse: collapse;
    }
    th {
      padding: var(--space-4) var(--space-6);
      color: var(--color-text-subtle);
      font-size: var(--text-sm);
      font-weight: 500;
      text-align: left;
    }
    td {
      padding: var(--space-4) var(--space-6);
      border-top: 1px solid var(--color-border);
    }
    .name {
      color: var(--color-text-strong);
      font-weight: 500;
    }
    .buttons {
      text-align: right;
      white-space: nowrap;
    }
    .empty {
      color: var(--color-text-subtle);
      text-align: center;
    }
  `,
})
export class ConnectionSettings {
  protected readonly badge = connectionBadge;
  protected readonly store = inject(ConnectionsStore);
  protected readonly panels = inject(PanelsStore);
  private readonly confirmations = inject(ConfirmationStore);
  private readonly toasts = inject(ToastStore);
  protected readonly detail = connectionDetail;
  protected readonly plain = isPlainFTP;

  protected lastConnected(connection: Connection): string {
    return isSetTime(connection.lastConnectedAt) ? formatDate(connection.lastConnectedAt) : 'Never';
  }

  protected async export(): Promise<void> {
    if (!inDesktopHost()) {
      return;
    }
    try {
      const path = await ApplicationService.ChooseSaveFile(
        'Export the connections',
        EXPORT_FILE_NAME,
      );
      if (path) {
        await ConnectionsService.Export(path);
        this.toasts.show(`Exported ${this.store.connections().length} connections`, 'success');
      }
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }

  protected async remove(connection: Connection): Promise<void> {
    const queued = inDesktopHost() ? await TransfersService.CountForConnection(connection.id) : 0;
    const transfers = queued > 0 ? ` Its ${queued} unfinished transfers will be canceled.` : '';
    const confirmed = await this.confirmations.ask({
      title: `Delete ${connection.name}?`,
      message: `Its saved secret, bookmarks and history go with it.${transfers} This cannot be undone.`,
      confirmLabel: 'Delete',
      tone: 'danger',
    });
    if (!confirmed || !inDesktopHost()) {
      return;
    }
    try {
      await ConnectionsService.DeleteConnection(connection.id);
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }
}
