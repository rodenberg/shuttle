import { inject, Injectable } from '@angular/core';
import type { MenuItem } from '@core/dialogs/context-menu-store';
import { PaneActions } from './pane-actions';
import { PaneFileActions } from './pane-file-actions';
import { isFolder } from './pane-sorting';
import type { PaneStore } from './pane-store';
import { UnfinishedUploadsCleaner } from './unfinished-uploads';

/** Builds the context menus of the panes, from what the session can do. */
@Injectable({ providedIn: 'root' })
export class PaneMenu {
  private readonly actions = inject(PaneActions);
  private readonly files = inject(PaneFileActions);
  private readonly cleaner = inject(UnfinishedUploadsCleaner);

  /** The menu of the selected entries, or of the folder when nothing is selected. */
  forSelection(pane: PaneStore): MenuItem[] {
    const targets = pane.targets();
    if (targets.length === 0) {
      return this.forFolder(pane);
    }
    const capabilities = pane.session()?.capabilities;
    const remote = pane.isRemote();
    const single = targets.length === 1;
    const singleFile = single && !isFolder(targets[0]);
    const s3 = remote && pane.session()?.protocol === 's3';
    const buckets = targets.some((entry) => entry.kind === 'bucket');
    const items: MenuItem[] = [
      {
        label: remote ? 'Download' : 'Upload',
        icon: remote ? 'download' : 'upload',
        run: () => void this.actions.transfer(pane, targets),
      },
      {
        label: 'Edit',
        icon: 'edit',
        disabled: !singleFile,
        run: () => void this.actions.edit(pane, targets[0]),
      },
      {
        label: 'Open',
        icon: 'external',
        disabled: !singleFile,
        run: () => void this.actions.openFile(pane, targets[0]),
      },
      {},
      {
        label: 'Rename',
        hint: 'F2',
        disabled: !single || buckets || (remote && capabilities?.rename === false),
        run: () => this.files.startRename(pane),
      },
      {
        label: 'Duplicate',
        disabled: !singleFile || (remote && pane.session()?.protocol === 'ftp'),
        run: () => void this.files.duplicate(pane),
      },
      { label: 'Move to…', disabled: buckets, run: () => void this.files.moveTo(pane) },
      {
        label: remote ? 'Delete' : 'Move to Trash',
        icon: 'trash',
        tone: 'danger',
        disabled: buckets,
        run: () => void this.files.delete(pane),
      },
      {},
    ];
    if (!s3 && (!remote || capabilities?.permissions)) {
      items.push({
        label: 'Permissions…',
        icon: 'lock',
        run: () => void this.files.permissions(pane),
      });
    }
    items.push({ label: 'Copy path', icon: 'copy', run: () => void this.files.copyPaths(pane) });
    if (remote) {
      items.push({
        label: 'Copy address',
        icon: 'link',
        run: () => void this.files.copyAddresses(pane),
      });
    }
    if (s3 && capabilities?.shareLinks) {
      items.push({
        label: 'Copy share link',
        icon: 'share',
        disabled: !singleFile,
        run: () => void this.files.copyShareLink(pane),
      });
    }
    if (!remote) {
      items.push({
        label: 'Reveal in Finder',
        icon: 'folderOpen',
        run: () => void this.files.reveal(pane),
      });
    }
    items.push({ label: 'Info', icon: 'info', hint: '⌘I', run: () => this.files.showInfo(pane) });
    items.push({}, ...this.folderItems(pane));
    return items;
  }

  /** The menu of the empty area of a pane. */
  forFolder(pane: PaneStore): MenuItem[] {
    const items: MenuItem[] = [];
    if (pane.isRemote() && pane.session()?.protocol === 's3' && !pane.listsBuckets()) {
      items.push({
        label: 'Clean up unfinished uploads…',
        icon: 'trash',
        run: () => void this.cleaner.clean(pane),
      });
      items.push({});
    }
    if (!pane.isRemote()) {
      items.push({
        label: 'Reveal in Finder',
        icon: 'folderOpen',
        run: () => void this.files.reveal(pane),
      });
    }
    items.push({ label: 'Copy path', icon: 'copy', run: () => void this.files.copyPaths(pane) });
    return [...items, {}, ...this.folderItems(pane)];
  }

  private folderItems(pane: PaneStore): MenuItem[] {
    return [
      {
        label: 'New folder',
        icon: 'folderPlus',
        disabled: pane.listsBuckets(),
        run: () => void this.files.newFolder(pane),
      },
      { label: 'Refresh', icon: 'refresh', hint: '⌘R', run: () => void pane.refresh() },
    ];
  }
}
