import { Component, computed, inject } from '@angular/core';
import { ContextMenuStore } from '@core/dialogs/context-menu-store';
import { PanelsStore, type SidebarView } from '@core/workspace/panels-store';
import { Icon } from '@shared/icon';
import { IconButton } from '@shared/icon-button';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import { SegmentedControl, type SegmentOption } from '@shared/segmented-control';
import { ConnectionActions } from '@features/connections/connection-actions';
import { ConnectionCommands } from '@features/connections/connection-commands';
import { QuickConnectBar } from '@features/connections/quick-connect-bar';
import { BookmarkList } from './bookmark-list';
import { CompactSidebar } from './compact-sidebar';
import { ConnectionsView } from './connections-view';
import { HistoryList } from './history-list';

/** The left column: connections, bookmarks or history, and the quick connect button. */
@Component({
  selector: 'app-sidebar',
  imports: [
    Icon,
    IconButton,
    TranslatePipe,
    SegmentedControl,
    ConnectionsView,
    BookmarkList,
    HistoryList,
    CompactSidebar,
    QuickConnectBar,
  ],
  templateUrl: './sidebar.html',
  styleUrl: './sidebar.css',
})
export class Sidebar {
  protected readonly panels = inject(PanelsStore);
  private readonly menus = inject(ContextMenuStore);
  private readonly actions = inject(ConnectionActions);
  protected readonly views: SegmentOption<SidebarView>[] = [
    { value: 'connections', label: 'Connections', icon: 'plugs' },
    { value: 'bookmarks', label: 'Bookmarks', icon: 'star' },
    { value: 'history', label: 'History', icon: 'history' },
  ];
  protected readonly view = computed(() => this.panels.sidebarView());

  constructor() {
    inject(ConnectionCommands);
  }

  protected add(event: MouseEvent): void {
    this.menus.openBelow(event, [
      { label: 'New connection', icon: 'plus', hint: '⌘N', run: () => this.panels.openEditor() },
      { label: 'New folder', icon: 'folderPlus', run: () => void this.actions.newFolder() },
      { label: 'Import…', icon: 'download', run: () => this.panels.importOpen.set(true) },
    ]);
  }
}
