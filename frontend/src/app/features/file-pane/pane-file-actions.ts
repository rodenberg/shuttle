import { inject, Injectable } from '@angular/core';
import type { Entry } from '@backend/domain';
import { Service as SessionsService } from '@backend/features/sessions';
import { ConfirmationStore } from '@core/dialogs/confirmation-store';
import { PromptStore } from '@core/dialogs/prompt-store';
import { ToastStore } from '@core/notifications/toast-store';
import { inDesktopHost } from '@core/runtime/desktop-host';
import { TransfersStore } from '@core/transfers/transfers-store';
import { PanelsStore } from '@core/workspace/panels-store';
import { copyText } from '@shared/clipboard';
import { remoteAddress } from './pane-addresses';
import { baseName, joinPath, parentPath, resolveTypedPath } from './pane-paths';
import { isFolder } from './pane-sorting';
import type { PaneStore } from './pane-store';
import { modeFromOctal, modeFromText, octalOf } from './permissions';

/** Above this many items, a delete count stops and says "more than". */
const COUNT_LIMIT = 10000;
const DEFAULT_SHARE_LINK_SECONDS = 86400;

/** File operations of one pane: folders, renames, deletes, permissions, paths. */
@Injectable({ providedIn: 'root' })
export class PaneFileActions {
  private readonly confirmations = inject(ConfirmationStore);
  private readonly prompts = inject(PromptStore);
  private readonly toasts = inject(ToastStore);
  private readonly panels = inject(PanelsStore);
  private readonly transfers = inject(TransfersStore);

  async newFolder(pane: PaneStore): Promise<void> {
    const name = await this.prompts.ask({
      title: 'New folder',
      label: 'Name',
      placeholder: 'untitled folder',
      confirmLabel: 'Create',
    });
    if (!name) {
      return;
    }
    await this.run(() =>
      SessionsService.MakeFolder(pane.backendSessionId(), joinPath(pane.path(), name)),
    );
  }

  startRename(pane: PaneStore): void {
    const [entry] = pane.targets();
    if (entry) {
      pane.selectOnly(entry.path);
      pane.renaming.set(entry.path);
    }
  }

  async rename(pane: PaneStore, entry: Entry, name: string): Promise<void> {
    pane.renaming.set(undefined);
    const trimmed = name.trim();
    if (!trimmed || trimmed === entry.name) {
      return;
    }
    if (/[\\/]/.test(trimmed)) {
      this.toasts.show('A name cannot hold a slash', 'error');
      return;
    }
    await this.run(() =>
      SessionsService.Rename(
        pane.backendSessionId(),
        entry.path,
        joinPath(parentPath(entry.path), trimmed),
      ),
    );
  }

  async moveTo(pane: PaneStore): Promise<void> {
    const targets = pane.targets();
    if (targets.length === 0) {
      return;
    }
    const typed = await this.prompts.ask({
      title: 'Move to',
      label: 'Folder',
      initialValue: pane.path(),
      confirmLabel: 'Move',
    });
    if (!typed) {
      return;
    }
    const folder = resolveTypedPath(typed, pane.path(), pane.home());
    await this.run(() =>
      SessionsService.Move(
        pane.backendSessionId(),
        targets.map((entry) => entry.path),
        folder,
      ),
    );
  }

  async duplicate(pane: PaneStore): Promise<void> {
    for (const entry of pane.targets().filter((target) => !isFolder(target))) {
      await this.run(() => SessionsService.Duplicate(pane.backendSessionId(), entry.path));
    }
  }

  /** Deletes after a confirmation that names what goes; local entries go to the Trash. */
  async delete(pane: PaneStore): Promise<void> {
    const targets = pane.targets();
    const session = pane.session();
    if (targets.length === 0 || !session) {
      return;
    }
    const folders = targets.filter((entry) => isFolder(entry)).length;
    const files = targets.length - folders;
    let items = targets.length;
    if (folders > 0 && inDesktopHost()) {
      try {
        items = await SessionsService.CountEntries(
          pane.backendSessionId(),
          targets.map((entry) => ({ path: entry.path, isFolder: isFolder(entry) })),
          COUNT_LIMIT,
        );
      } catch {
        items = targets.length;
      }
    }
    const what = describeCount(files, folders, items);
    const local = !pane.isRemote();
    const confirmed = await this.confirmations.ask({
      title: local ? 'Move to the Trash' : 'Delete',
      message: local
        ? `Move ${what} to the Trash?`
        : `Delete ${what} from ${session.name}? This cannot be undone.`,
      confirmLabel: local ? 'Move to Trash' : 'Delete',
      tone: 'danger',
    });
    if (!confirmed || !inDesktopHost()) {
      return;
    }
    await this.run(() =>
      SessionsService.Delete(
        pane.backendSessionId(),
        targets.map((entry) => ({ path: entry.path, isFolder: isFolder(entry) })),
      ),
    );
    pane.setSelection({ paths: new Set(), anchor: undefined, cursor: undefined });
  }

  /** Asks for an octal mode; folders offer to apply it to their content. */
  async permissions(pane: PaneStore): Promise<void> {
    const targets = pane.targets();
    if (targets.length === 0) {
      return;
    }
    const answer = await this.prompts.askWithOption({
      title: 'Permissions',
      label: 'Mode (octal, such as 644 or 755)',
      initialValue: octalOf(modeFromText(targets[0].permissions)),
      confirmLabel: 'Apply',
      option: targets.some((entry) => isFolder(entry))
        ? { label: 'Apply to everything inside the folders', hint: 'Files and folders alike' }
        : undefined,
    });
    const mode = answer ? modeFromOctal(answer.value) : undefined;
    if (!answer) {
      return;
    }
    if (mode === undefined) {
      this.toasts.show('Type three digits from 0 to 7, such as 644', 'error');
      return;
    }
    await this.setPermissions(
      pane,
      targets.map((entry) => entry.path),
      mode,
      answer.checked,
    );
  }

  async setPermissions(
    pane: PaneStore,
    paths: string[],
    mode: number,
    recursive: boolean,
  ): Promise<void> {
    await this.run(() =>
      SessionsService.SetPermissions(pane.backendSessionId(), paths, mode, recursive),
    );
  }

  async copyPaths(pane: PaneStore): Promise<void> {
    const targets = pane.targets();
    const text = targets.length > 0 ? targets.map((entry) => entry.path).join('\n') : pane.path();
    await copyText(text);
    this.toasts.show(
      targets.length > 1 ? `${targets.length} paths copied` : 'Path copied',
      'success',
    );
  }

  async copyAddresses(pane: PaneStore): Promise<void> {
    const session = pane.session();
    if (!session) {
      return;
    }
    const targets = pane.targets();
    const paths = targets.length > 0 ? targets.map((entry) => entry.path) : [pane.path()];
    await copyText(paths.map((path) => remoteAddress(session, path)).join('\n'));
    this.toasts.show('Address copied', 'success');
  }

  /** Makes a share link with the default expiry and copies it. */
  async copyShareLink(pane: PaneStore): Promise<void> {
    const [entry] = pane.targets();
    if (!entry || isFolder(entry) || !inDesktopHost()) {
      return;
    }
    const seconds = this.transfers.preferences()?.shareLinkSeconds || DEFAULT_SHARE_LINK_SECONDS;
    try {
      const link = await SessionsService.ShareLink(pane.sessionId(), entry.path, seconds);
      await copyText(link.address);
      this.toasts.show(`Share link for ${baseName(entry.path)} copied`, 'success');
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }

  async reveal(pane: PaneStore): Promise<void> {
    const [entry] = pane.targets();
    if (inDesktopHost()) {
      await this.run(() => SessionsService.RevealLocal(entry?.path ?? pane.path()));
    }
  }

  showInfo(pane: PaneStore): void {
    const [entry] = pane.targets();
    if (entry) {
      pane.selectOnly(entry.path);
    }
    this.panels.toggleInspector(true);
  }

  async goTo(pane: PaneStore): Promise<void> {
    const typed = await this.prompts.ask({
      title: 'Go to folder',
      label: 'Path',
      initialValue: pane.path(),
      confirmLabel: 'Go',
    });
    if (typed) {
      await pane.load(resolveTypedPath(typed, pane.path(), pane.home()));
    }
  }

  private async run(call: () => Promise<unknown>): Promise<void> {
    if (!inDesktopHost()) {
      return;
    }
    try {
      await call();
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }
}

/** "3 files and 1 folder (214 items)". */
export function describeCount(files: number, folders: number, items: number): string {
  const parts: string[] = [];
  if (files > 0) {
    parts.push(files === 1 ? '1 file' : `${files} files`);
  }
  if (folders > 0) {
    parts.push(folders === 1 ? '1 folder' : `${folders} folders`);
  }
  const text = parts.join(' and ');
  if (folders === 0 || items <= files + folders) {
    return text;
  }
  const total =
    items >= COUNT_LIMIT
      ? `more than ${COUNT_LIMIT.toLocaleString('en-US')}`
      : items.toLocaleString('en-US');
  return `${text} (${total} items)`;
}
