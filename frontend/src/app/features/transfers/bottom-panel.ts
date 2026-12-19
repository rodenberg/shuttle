import { Component, computed, inject } from '@angular/core';
import { SessionsStore } from '@core/sessions/sessions-store';
import { TAB_STATUSES, TransfersStore } from '@core/transfers/transfers-store';
import { PanelsStore, type TransfersTab } from '@core/workspace/panels-store';
import { IconButton } from '@shared/icon-button';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import { LogView } from './log-view';
import { ResumeBanner } from './resume-banner';
import { SpeedLimitMenu } from './speed-limit-menu';
import { TransferList } from './transfer-list';

const LOG_TAB = 'log';

/** The bottom panel: the four transfer tabs, and the log of the selected session. */
@Component({
  selector: 'app-bottom-panel',
  imports: [IconButton, TranslatePipe, LogView, ResumeBanner, SpeedLimitMenu, TransferList],
  templateUrl: './bottom-panel.html',
  styleUrl: './bottom-panel.css',
})
export class BottomPanel {
  protected readonly panels = inject(PanelsStore);
  protected readonly store = inject(TransfersStore);
  private readonly sessions = inject(SessionsStore);

  protected readonly tabs = computed(() => {
    const summary = this.store.summary();
    const lists = this.store.lists();
    return [
      { identifier: 'active' as TransfersTab, label: 'Active', count: summary.active },
      {
        identifier: 'queued' as TransfersTab,
        label: 'Queued',
        count: summary.queued + summary.paused,
      },
      {
        identifier: 'finished' as TransfersTab,
        label: 'Finished',
        count: Math.max(summary.finished, lists.finished.length),
      },
      { identifier: 'failed' as TransfersTab, label: 'Failed', count: summary.failed },
    ];
  });
  protected readonly current = computed(() =>
    this.panels.bottomTab() === LOG_TAB ? LOG_TAB : this.panels.transfersTab(),
  );
  protected readonly transfers = computed(() => this.store.lists()[this.panels.transfersTab()]);
  protected readonly session = computed(() => this.sessions.selected());
  protected readonly paused = computed(() => {
    const summary = this.store.summary();
    return summary.active === 0 && summary.queued === 0 && summary.paused > 0;
  });
  protected readonly emptyText = computed(() => {
    switch (this.panels.transfersTab()) {
      case 'queued':
        return 'Nothing is waiting.';
      case 'finished':
        return 'No finished transfers yet.';
      case 'failed':
        return 'Nothing failed.';
    }
    return 'Nothing is transferring. Drag files between the panes to start.';
  });

  protected choose(tab: TransfersTab): void {
    this.panels.bottomTab.set('transfers');
    this.panels.setTransfersTab(tab);
  }

  protected chooseLog(): void {
    this.panels.showLog();
  }

  /** Statuses of a tab, for tests and labels. */
  protected readonly statuses = TAB_STATUSES;
}
