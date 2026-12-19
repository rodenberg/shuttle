import { computed, inject, Injectable } from '@angular/core';
import { ApplicationService } from '@backend/app';
import { inDesktopHost } from '@core/runtime/desktop-host';
import { CommandRegistry } from '@core/shortcuts/command-registry';
import { ThemeStore } from '@core/theme/theme-store';
import { TransfersStore } from '@core/transfers/transfers-store';
import { PanelsStore } from '@core/workspace/panels-store';

/**
 * Registers the commands of the window itself: palette, settings, panels,
 * appearance. It also tells the backend whether the window is in front, so
 * system notifications only go out while it is not.
 */
@Injectable({ providedIn: 'root' })
export class WorkspaceCommands {
  private readonly registry = inject(CommandRegistry);
  private readonly panels = inject(PanelsStore);
  private readonly transfers = inject(TransfersStore);
  private readonly themes = inject(ThemeStore);
  /** True when nothing runs or waits, so "pause all" resumes instead. */
  private readonly allPaused = computed(() => {
    const summary = this.transfers.summary();
    return summary.active === 0 && summary.queued === 0 && summary.paused > 0;
  });

  constructor() {
    this.registry.register(
      {
        identifier: 'palette.open',
        title: 'Command palette',
        group: 'General',
        icon: 'command',
        shortcut: 'Mod+K',
        run: () =>
          this.panels.paletteOpen()
            ? this.panels.paletteOpen.set(false)
            : this.panels.openPalette(),
      },
      {
        identifier: 'settings.open',
        title: 'Settings',
        group: 'General',
        icon: 'settings',
        shortcut: 'Mod+,',
        run: () => this.panels.openSettings(this.panels.settingsSection()),
      },
      {
        identifier: 'transfers.toggle',
        title: 'Show or hide the transfers panel',
        group: 'Transfers',
        icon: 'swap',
        shortcut: 'Mod+J',
        run: () => this.panels.toggleTransfers(),
      },
      {
        identifier: 'transfers.pauseAll',
        title: 'Pause or resume all transfers',
        group: 'Transfers',
        icon: 'pause',
        available: () => {
          const summary = this.transfers.summary();
          return summary.active + summary.queued + summary.paused > 0;
        },
        reason: () => 'Nothing is transferring',
        run: () => void (this.allPaused() ? this.transfers.resumeAll() : this.transfers.pauseAll()),
      },
      {
        identifier: 'sidebar.toggle',
        title: 'Show or hide the sidebar',
        group: 'View',
        icon: 'sidebar',
        shortcut: 'Mod+Shift+B',
        run: () => this.panels.toggleSidebar(),
      },
      {
        identifier: 'inspector.toggle',
        title: 'Show or hide the inspector',
        group: 'View',
        icon: 'info',
        run: () => this.panels.toggleInspector(),
      },
      {
        identifier: 'theme.cycle',
        title: 'Cycle light, dark and system appearance',
        group: 'View',
        icon: 'sun',
        run: () => this.themes.cyclePreference(),
      },
    );
    this.reportWindowFocus();
  }

  /** Tells the backend when the window comes to the front or leaves it. */
  private reportWindowFocus(): void {
    if (!inDesktopHost()) {
      return;
    }
    const report = (focused: boolean) =>
      void ApplicationService.SetWindowFocused(focused).catch(() => undefined);
    window.addEventListener('focus', () => report(true));
    window.addEventListener('blur', () => report(false));
    report(document.hasFocus());
  }
}
