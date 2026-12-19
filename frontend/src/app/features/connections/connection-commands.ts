import { inject, Injectable } from '@angular/core';
import { ApplicationService } from '@backend/app';
import { Service as ConnectionsService } from '@backend/features/connections';
import { ToastStore } from '@core/notifications/toast-store';
import { inDesktopHost } from '@core/runtime/desktop-host';
import { CommandRegistry } from '@core/shortcuts/command-registry';
import { PanelsStore } from '@core/workspace/panels-store';

const EXPORT_FILE_NAME = 'shuttle-connections.json';

/** Registers the commands of the connections: new, quick connect, import, export. */
@Injectable({ providedIn: 'root' })
export class ConnectionCommands {
  private readonly panels = inject(PanelsStore);
  private readonly toasts = inject(ToastStore);

  constructor() {
    inject(CommandRegistry).register(
      {
        identifier: 'connection.new',
        title: 'New connection',
        group: 'Connections',
        icon: 'plus',
        shortcut: 'Mod+N',
        run: () => this.panels.openEditor(),
      },
      {
        identifier: 'connection.quick',
        title: 'Quick connect',
        group: 'Connections',
        icon: 'lightning',
        shortcut: 'Mod+Shift+N',
        run: () => this.quickConnect(),
      },
      {
        identifier: 'connections.import',
        title: 'Import connections',
        group: 'Connections',
        icon: 'download',
        run: () => this.panels.importOpen.set(true),
      },
      {
        identifier: 'connections.export',
        title: 'Export connections',
        group: 'Connections',
        icon: 'export',
        run: () => void this.export(),
      },
    );
  }

  /** Opens the quick connect popover of the sidebar, expanding it when needed. */
  private quickConnect(): void {
    if (this.panels.compactSidebar()) {
      this.panels.toggleCompactSidebar();
    }
    if (this.panels.sidebarHidden()) {
      this.panels.toggleSidebar();
    }
    this.panels.quickConnectOpen.set(true);
  }

  /** Writes every connection, without secrets, to a JSON file the user chooses. */
  private async export(): Promise<void> {
    if (!inDesktopHost()) {
      return;
    }
    try {
      const path = await ApplicationService.ChooseSaveFile('Export connections', EXPORT_FILE_NAME);
      if (!path) {
        return;
      }
      await ConnectionsService.Export(path);
      this.toasts.show('Connections exported, without their secrets', 'success');
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }
}
