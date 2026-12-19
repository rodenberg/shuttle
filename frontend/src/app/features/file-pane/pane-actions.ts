import { inject, Injectable } from '@angular/core';
import type { Entry, FilesDroppedEvent } from '@backend/domain';
import { ApplicationService } from '@backend/app';
import { Service as SessionsService } from '@backend/features/sessions';
import { Service as TransfersService } from '@backend/features/transfers';
import { EditsStore } from '@core/editing/edits-store';
import { ToastStore } from '@core/notifications/toast-store';
import { inDesktopHost } from '@core/runtime/desktop-host';
import { onRuntimeEvent } from '@core/runtime/runtime-events';
import { SessionPreferencesStore } from '@core/settings/session-preferences-store';
import { SessionsStore } from '@core/sessions/sessions-store';
import { ActivePaneStore } from '@core/workspace/active-pane-store';
import { PanelsStore } from '@core/workspace/panels-store';
import type { DraggedEntries } from './pane-drag';
import { isFolder } from './pane-sorting';
import { baseName, LOCAL_SESSION, type PaneSide } from './pane-paths';
import type { PaneStore } from './pane-store';

/**
 * What the panes do with entries that crosses panes: transfers, drops,
 * double clicks and opening files.
 */
@Injectable({ providedIn: 'root' })
export class PaneActions {
  private readonly sessions = inject(SessionsStore);
  private readonly panes = inject(ActivePaneStore);
  private readonly panels = inject(PanelsStore);
  private readonly toasts = inject(ToastStore);
  private readonly edits = inject(EditsStore);
  private readonly preferences = inject(SessionPreferencesStore);

  constructor() {
    onRuntimeEvent<FilesDroppedEvent>(
      'files:dropped',
      (event) => void this.droppedFromSystem(event),
    );
  }

  /** Sends the selection of a pane to the folder of the other side. */
  async transfer(pane: PaneStore, entries: Entry[] = pane.targets()): Promise<void> {
    if (entries.length === 0) {
      return;
    }
    const session = pane.session();
    if (!session) {
      return;
    }
    const targets = entries.map((entry) => ({ path: entry.path, isFolder: isFolder(entry) }));
    if (pane.side() === 'local') {
      const remote = this.panes.pane(session.id, 'remote');
      await this.upload(
        session.id,
        targets.map((target) => target.path),
        remote?.path() || session.remotePath,
      );
    } else {
      const local = this.panes.pane(session.id, 'local');
      const folder =
        local?.path() ||
        session.localPath ||
        (inDesktopHost() ? await SessionsService.LocalHome() : '');
      await this.download(session.id, targets, folder);
    }
  }

  async upload(sessionId: string, localPaths: string[], remoteFolder: string): Promise<void> {
    if (!inDesktopHost() || localPaths.length === 0) {
      return;
    }
    try {
      await TransfersService.Upload({ sessionId, localPaths, remoteFolder, origin: 'command' });
      this.showQueue();
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }

  async download(
    sessionId: string,
    targets: { path: string; isFolder: boolean }[],
    localFolder: string,
  ): Promise<void> {
    if (!inDesktopHost() || targets.length === 0) {
      return;
    }
    try {
      await TransfersService.Download({ sessionId, targets, localFolder, origin: 'command' });
      this.showQueue();
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }

  /** Asks for local files and uploads them, for a session without its local pane. */
  async chooseAndUpload(pane: PaneStore): Promise<void> {
    if (!inDesktopHost()) {
      return;
    }
    const paths = (await ApplicationService.ChooseFiles('Upload', '', false)) ?? [];
    await this.upload(pane.sessionId(), paths, pane.path());
  }

  /** Handles entries dropped on a pane or one of its folders. */
  async drop(
    dragged: DraggedEntries,
    target: { sessionId: string; side: PaneSide; folder: string },
    copy: boolean,
  ): Promise<void> {
    const paths = dragged.targets.map((item) => item.path);
    if (dragged.sessionId === target.sessionId && dragged.side === target.side) {
      if (dragged.folder === target.folder || paths.includes(target.folder)) {
        return;
      }
      await this.moveOrCopy(dragged, target.folder, copy);
      return;
    }
    if (dragged.side === 'local' && target.side === 'remote') {
      await this.upload(target.sessionId, paths, target.folder);
    } else if (dragged.side === 'remote' && target.side === 'local') {
      await this.download(dragged.sessionId, dragged.targets, target.folder);
    } else if (dragged.side === 'remote' && target.side === 'remote') {
      await this.copyBetweenSessions(dragged, target.sessionId, target.folder);
    } else {
      await this.moveOrCopy({ ...dragged, sessionId: target.sessionId }, target.folder, copy);
    }
  }

  async copyBetweenSessions(
    dragged: DraggedEntries,
    sessionId: string,
    folder: string,
  ): Promise<void> {
    if (!inDesktopHost()) {
      return;
    }
    try {
      await TransfersService.Copy({
        sourceSessionId: dragged.sessionId,
        targets: dragged.targets,
        destinationSessionId: sessionId,
        destinationFolder: folder,
        origin: 'drag',
      });
      this.showQueue();
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }

  /** Double click or Enter: enters a folder, else runs the chosen action. */
  async open(pane: PaneStore, entry: Entry): Promise<void> {
    if (isFolder(entry)) {
      await pane.enter(entry);
      return;
    }
    switch (this.preferences.values().doubleClickAction) {
      case 'edit':
        await this.edit(pane, entry);
        return;
      case 'nothing':
        return;
      default:
        await this.transfer(pane, [entry]);
    }
  }

  async edit(pane: PaneStore, entry: Entry): Promise<void> {
    if (!pane.isRemote()) {
      await this.openFile(pane, entry);
      return;
    }
    try {
      await this.edits.edit(pane.sessionId(), entry.path);
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }

  async openFile(pane: PaneStore, entry: Entry): Promise<void> {
    if (!inDesktopHost()) {
      return;
    }
    try {
      if (pane.isRemote()) {
        this.toasts.show(`Opening ${entry.name}…`);
        await SessionsService.OpenRemote(pane.sessionId(), entry.path);
      } else {
        await SessionsService.OpenLocal(entry.path);
      }
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }

  private async moveOrCopy(dragged: DraggedEntries, folder: string, copy: boolean): Promise<void> {
    if (!inDesktopHost()) {
      return;
    }
    const sessionId = dragged.side === 'local' ? LOCAL_SESSION : dragged.sessionId;
    const paths = dragged.targets.map((item) => item.path);
    try {
      if (copy) {
        await SessionsService.Copy(sessionId, paths, folder);
      } else {
        await SessionsService.Move(sessionId, paths, folder);
      }
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }

  private async droppedFromSystem(event: FilesDroppedEvent): Promise<void> {
    const paths = event.paths ?? [];
    if (paths.length === 0) {
      return;
    }
    if (event.target !== 'remote') {
      this.toasts.show('Drop files on the remote pane to upload them');
      return;
    }
    await this.upload(event.sessionId, paths, event.folder);
    const names = paths.length === 1 ? baseName(paths[0]) : `${paths.length} items`;
    this.toasts.show(`Uploading ${names}`, 'information');
  }

  private showQueue(): void {
    if (!this.panels.transfersOpen()) {
      this.panels.showTransfers('active');
    }
  }
}
