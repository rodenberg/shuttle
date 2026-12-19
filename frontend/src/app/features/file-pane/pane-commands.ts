import { inject, Injectable } from '@angular/core';
import { BookmarksStore } from '@core/connections/bookmarks-store';
import { SessionPreferencesStore } from '@core/settings/session-preferences-store';
import { CommandRegistry, type Command } from '@core/shortcuts/command-registry';
import { SessionsStore } from '@core/sessions/sessions-store';
import { ActivePaneStore } from '@core/workspace/active-pane-store';
import { PanelsStore } from '@core/workspace/panels-store';
import { SessionClosing } from '@features/sessions/session-closing';
import { PaneActions } from './pane-actions';
import { PaneFileActions } from './pane-file-actions';
import { baseName } from './pane-paths';
import { isFolder } from './pane-sorting';
import type { PaneStore } from './pane-store';

const TAB_SHORTCUTS = 9;
const GROUP_TABS = 'Tabs';
const GROUP_PANES = 'Panes';
const GROUP_FILES = 'Files';

/** True when the keyboard is in a file list, not in a text field. */
function focusInPane(): boolean {
  const element = document.activeElement;
  return (
    !!element?.closest('app-file-pane') && !element.closest('input, textarea, [contenteditable]')
  );
}

/** Registers the commands of section 12 that act on tabs, panes and files. */
@Injectable({ providedIn: 'root' })
export class PaneCommands {
  private readonly registry = inject(CommandRegistry);
  private readonly sessions = inject(SessionsStore);
  private readonly panes = inject(ActivePaneStore);
  private readonly panels = inject(PanelsStore);
  private readonly actions = inject(PaneActions);
  private readonly files = inject(PaneFileActions);
  private readonly bookmarks = inject(BookmarksStore);
  private readonly preferences = inject(SessionPreferencesStore);
  private readonly closing = inject(SessionClosing);

  constructor() {
    this.registry.register(...this.tabCommands(), ...this.paneCommands(), ...this.fileCommands());
  }

  private tabCommands(): Command[] {
    const hasSession = () => !!this.sessions.selected();
    const selectTab: Command[] = Array.from({ length: TAB_SHORTCUTS }, (_, index) => ({
      identifier: `session.select.${index + 1}`,
      title: `Go to tab ${index + 1}`,
      group: GROUP_TABS,
      shortcut: `Mod+${index + 1}`,
      available: () => this.sessions.sessions().length > index,
      run: () => this.sessions.select(this.sessions.sessions()[index].id),
    }));
    return [
      {
        identifier: 'session.new',
        title: 'New tab',
        group: GROUP_TABS,
        icon: 'plus',
        shortcut: 'Mod+T',
        run: () => this.panels.openPalette('connections'),
      },
      {
        identifier: 'session.close',
        title: 'Close the tab',
        group: GROUP_TABS,
        icon: 'close',
        shortcut: 'Mod+W',
        available: hasSession,
        run: () => void this.closing.close(this.sessions.selected()!),
      },
      {
        identifier: 'session.next',
        title: 'Next tab',
        group: GROUP_TABS,
        shortcut: 'Control+Tab',
        available: hasSession,
        run: () => this.sessions.selectRelative(1),
      },
      {
        identifier: 'session.previous',
        title: 'Previous tab',
        group: GROUP_TABS,
        shortcut: 'Control+Shift+Tab',
        available: hasSession,
        run: () => this.sessions.selectRelative(-1),
      },
      ...selectTab,
      {
        identifier: 'session.reconnect',
        title: 'Reconnect',
        group: GROUP_TABS,
        icon: 'reconnect',
        shortcut: 'Mod+Shift+R',
        available: hasSession,
        run: () => void this.sessions.reconnect(this.sessions.selectedId()!),
      },
      {
        identifier: 'session.disconnect',
        title: 'Disconnect',
        group: GROUP_TABS,
        icon: 'plug',
        available: () => this.sessions.selected()?.state === 'connected',
        run: () => void this.sessions.disconnect(this.sessions.selectedId()!),
      },
    ];
  }

  private paneCommands(): Command[] {
    const pane = () => this.panes.active();
    const withPane = (run: (active: PaneStore) => unknown) => () => {
      const active = pane();
      if (active) {
        void run(active);
      }
    };
    const hasPane = () => !!pane();
    return [
      {
        identifier: 'pane.switch',
        title: 'Switch pane',
        group: GROUP_PANES,
        shortcut: 'Tab',
        available: () => focusInPane() && !this.sessions.selected()?.localHidden,
        run: withPane((active) => this.switchPane(active)),
      },
      {
        identifier: 'pane.up',
        title: 'Go up',
        group: GROUP_PANES,
        icon: 'up',
        shortcut: 'Mod+ArrowUp',
        available: hasPane,
        run: withPane((active) => active.goUp()),
      },
      {
        identifier: 'pane.open',
        title: 'Open the selection',
        group: GROUP_PANES,
        shortcut: 'Mod+ArrowDown',
        available: () => (pane()?.targets().length ?? 0) > 0,
        run: withPane((active) => this.actions.open(active, active.targets()[0])),
      },
      {
        identifier: 'pane.goTo',
        title: 'Go to folder…',
        group: GROUP_PANES,
        icon: 'folderOpen',
        shortcut: 'Mod+Shift+G',
        available: hasPane,
        run: withPane((active) => this.files.goTo(active)),
      },
      {
        identifier: 'pane.refresh',
        title: 'Refresh',
        group: GROUP_PANES,
        icon: 'refresh',
        shortcut: 'Mod+R',
        available: hasPane,
        run: withPane((active) => active.refresh()),
      },
      {
        identifier: 'pane.filter',
        title: 'Filter the pane',
        group: GROUP_PANES,
        icon: 'filter',
        shortcut: 'Mod+F',
        available: hasPane,
        run: withPane((active) => active.openFilter()),
      },
      {
        identifier: 'pane.toggleHidden',
        title: 'Show or hide hidden files',
        group: GROUP_PANES,
        icon: 'hide',
        shortcut: 'Mod+Shift+.',
        run: () =>
          void this.preferences.change({ showHidden: !this.preferences.values().showHidden }),
      },
      {
        identifier: 'pane.toggleLocal',
        title: 'Show or hide the local pane',
        group: GROUP_PANES,
        icon: 'columns',
        shortcut: 'Mod+\\',
        available: () => !!this.sessions.selected(),
        run: () => this.sessions.toggleLocalPane(this.sessions.selectedId()!),
      },
      {
        identifier: 'compare.open',
        title: 'Compare the two folders',
        group: GROUP_PANES,
        icon: 'compare',
        shortcut: 'Mod+Shift+D',
        available: () => this.sessions.selected()?.state === 'connected',
        run: () => this.panels.compareOpen.set(true),
      },
      {
        identifier: 'bookmark.add',
        title: 'Bookmark this folder',
        group: GROUP_PANES,
        icon: 'star',
        shortcut: 'Mod+B',
        available: () => !!this.remotePane()?.session()?.connectionId,
        run: () => this.bookmark(),
      },
    ];
  }

  private fileCommands(): Command[] {
    const pane = () => this.panes.active();
    const hasTargets = () => (pane()?.targets().length ?? 0) > 0;
    const needsSelection = () => (hasTargets() ? undefined : 'Needs a selected file');
    const singleFile = () => {
      const targets = pane()?.targets() ?? [];
      return targets.length === 1 && !isFolder(targets[0]);
    };
    const withPane = (run: (active: PaneStore) => unknown) => () => {
      const active = pane();
      if (active) {
        void run(active);
      }
    };
    const s3 = () => pane()?.isRemote() && pane()?.session()?.protocol === 's3';
    return [
      {
        identifier: 'transfer.upload',
        title: 'Upload the selection',
        group: GROUP_FILES,
        icon: 'upload',
        shortcut: 'Mod+U',
        available: () =>
          this.localPane()?.targets().length !== undefined &&
          (this.localPane()?.targets().length ?? 0) > 0,
        reason: () => 'Needs a selection in the local pane',
        run: () => void this.actions.transfer(this.localPane()!),
      },
      {
        identifier: 'transfer.download',
        title: 'Download the selection',
        group: GROUP_FILES,
        icon: 'download',
        shortcut: 'Mod+D',
        available: () => (this.remotePane()?.targets().length ?? 0) > 0,
        reason: () => 'Needs a selection in the remote pane',
        run: () => void this.actions.transfer(this.remotePane()!),
      },
      {
        identifier: 'file.newFolder',
        title: 'New folder',
        group: GROUP_FILES,
        icon: 'folderPlus',
        shortcut: 'Mod+Shift+F',
        available: () => !!pane(),
        run: withPane((active) => this.files.newFolder(active)),
      },
      {
        identifier: 'file.rename',
        title: 'Rename',
        group: GROUP_FILES,
        icon: 'edit',
        shortcut: 'F2',
        available: () => focusInPane() && hasTargets(),
        reason: needsSelection,
        run: withPane((active) => this.files.startRename(active)),
      },
      {
        identifier: 'file.delete',
        title: 'Delete',
        group: GROUP_FILES,
        icon: 'trash',
        shortcut: 'Mod+Backspace',
        available: () => focusInPane() && hasTargets(),
        reason: needsSelection,
        run: withPane((active) => this.files.delete(active)),
      },
      {
        identifier: 'file.edit',
        title: 'Edit in the editor',
        group: GROUP_FILES,
        icon: 'edit',
        shortcut: 'Mod+E',
        available: singleFile,
        reason: needsSelection,
        run: withPane((active) => this.actions.edit(active, active.targets()[0])),
      },
      {
        identifier: 'file.info',
        title: 'Info',
        group: GROUP_FILES,
        icon: 'info',
        shortcut: 'Mod+I',
        available: () => !!pane(),
        run: withPane((active) => this.files.showInfo(active)),
      },
      {
        identifier: 'file.copyPath',
        title: 'Copy path',
        group: GROUP_FILES,
        icon: 'copy',
        shortcut: 'Mod+Shift+C',
        available: () => !!pane(),
        run: withPane((active) => this.files.copyPaths(active)),
      },
      {
        identifier: 'file.shareLink',
        title: 'Copy a share link',
        group: GROUP_FILES,
        icon: 'share',
        available: () => !!s3() && singleFile(),
        reason: () => 'Needs a selected object on S3',
        run: withPane((active) => this.files.copyShareLink(active)),
      },
    ];
  }

  private localPane(): PaneStore | undefined {
    const session = this.sessions.selected();
    return session ? this.panes.pane(session.id, 'local') : undefined;
  }

  private remotePane(): PaneStore | undefined {
    const session = this.sessions.selected();
    return session ? this.panes.pane(session.id, 'remote') : undefined;
  }

  private switchPane(active: PaneStore): void {
    const other = this.panes.opposite(active);
    if (other) {
      this.sessions.setFocusedPane(other.sessionId(), other.side());
      other.focusRequest.update((count) => count + 1);
    }
  }

  private bookmark(): void {
    const remote = this.remotePane();
    const connectionId = remote?.session()?.connectionId;
    if (remote && connectionId) {
      void this.bookmarks.add(
        connectionId,
        remote.path(),
        baseName(remote.path()) || remote.path(),
      );
    }
  }
}
