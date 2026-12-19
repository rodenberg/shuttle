import { inject, Injectable } from '@angular/core';
import type { Connection, Folder } from '@backend/domain';
import { Service as ConnectionsService } from '@backend/features/connections';
import { Service as TransfersService } from '@backend/features/transfers';
import { ConnectionsStore } from '@core/connections/connections-store';
import { ConfirmationStore } from '@core/dialogs/confirmation-store';
import { PromptStore } from '@core/dialogs/prompt-store';
import { ToastStore } from '@core/notifications/toast-store';
import { inDesktopHost } from '@core/runtime/desktop-host';
import { SessionsStore } from '@core/sessions/sessions-store';
import { UNSET_TIME } from '@shared/format';

/** What the sidebar, the editor and the palette do with connections and folders. */
@Injectable({ providedIn: 'root' })
export class ConnectionActions {
  private readonly confirmations = inject(ConfirmationStore);
  private readonly prompts = inject(PromptStore);
  private readonly toasts = inject(ToastStore);
  private readonly sessions = inject(SessionsStore);
  private readonly connections = inject(ConnectionsStore);

  async connect(connection: Connection, inNewTab = false): Promise<void> {
    try {
      await this.sessions.open(connection.id, inNewTab);
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }

  /** Deletes after a confirmation that names what goes with it. Returns whether it was deleted. */
  async delete(connection: Connection): Promise<boolean> {
    const queued = inDesktopHost() ? await TransfersService.CountForConnection(connection.id) : 0;
    const transfers =
      queued > 0
        ? ` ${queued} queued ${queued === 1 ? 'transfer' : 'transfers'} will be canceled.`
        : '';
    const confirmed = await this.confirmations.ask({
      title: `Delete ${connection.name}?`,
      message: `Its saved secret, bookmarks and history are deleted too.${transfers} This cannot be undone.`,
      confirmLabel: 'Delete',
      tone: 'danger',
    });
    if (!confirmed) {
      return false;
    }
    try {
      if (inDesktopHost()) {
        await ConnectionsService.DeleteConnection(connection.id);
      }
      return true;
    } catch (error) {
      this.toasts.showFailure(error);
      return false;
    }
  }

  async duplicate(connection: Connection): Promise<void> {
    try {
      if (inDesktopHost()) {
        const copy = await ConnectionsService.DuplicateConnection(connection.id);
        this.toasts.show(`Duplicated as ${copy.name}`, 'success');
      }
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }

  async toggleStar(connection: Connection): Promise<void> {
    try {
      await this.connections.setStarred(connection.id, !connection.starred);
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }

  async copyAddress(connection: Connection): Promise<void> {
    await navigator.clipboard.writeText(addressOf(connection));
    this.toasts.show('Address copied', 'success');
  }

  async newFolder(): Promise<void> {
    const name = await this.prompts.ask({
      title: 'New folder',
      label: 'Name',
      confirmLabel: 'Create',
    });
    if (name) {
      await this.saveFolder({ id: '', name, position: 0, collapsed: false, createdAt: UNSET_TIME });
    }
  }

  async renameFolder(folder: Folder): Promise<void> {
    const name = await this.prompts.ask({
      title: 'Rename folder',
      label: 'Name',
      initialValue: folder.name,
      confirmLabel: 'Rename',
    });
    if (name && name !== folder.name) {
      await this.saveFolder({ ...folder, name });
    }
  }

  async deleteFolder(folder: Folder, count: number): Promise<void> {
    const confirmed = await this.confirmations.ask({
      title: `Delete the folder ${folder.name}?`,
      message:
        count > 0
          ? `Its ${count} ${count === 1 ? 'connection moves' : 'connections move'} out of it. No connection is deleted.`
          : 'The folder is empty.',
      confirmLabel: 'Delete folder',
      tone: 'danger',
    });
    if (confirmed && inDesktopHost()) {
      try {
        await ConnectionsService.DeleteFolder(folder.id);
      } catch (error) {
        this.toasts.showFailure(error);
      }
    }
  }

  private async saveFolder(folder: Folder): Promise<void> {
    try {
      if (inDesktopHost()) {
        await ConnectionsService.SaveFolder(folder);
      }
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }
}

/** The address of a connection, as sftp://user@host:port or s3://bucket. */
export function addressOf(connection: Connection): string {
  if (connection.protocol === 's3') {
    return `s3://${connection.s3?.bucket ?? ''}`;
  }
  const scheme =
    connection.protocol === 'ftp'
      ? connection.ftp?.encryption === 'none'
        ? 'ftp'
        : 'ftps'
      : 'sftp';
  const user = connection.user ? `${connection.user}@` : '';
  const port = connection.port ? `:${connection.port}` : '';
  return `${scheme}://${user}${connection.host}${port}`;
}
