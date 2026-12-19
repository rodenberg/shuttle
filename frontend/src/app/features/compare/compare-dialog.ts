import { Component, computed, inject } from '@angular/core';
import { ToastStore } from '@core/notifications/toast-store';
import { readFailure } from '@core/runtime/failure';
import { TransfersStore } from '@core/transfers/transfers-store';
import { PanelsStore } from '@core/workspace/panels-store';
import { DialogFrame } from '@shared/dialog-frame';
import { formatSize } from '@shared/format';
import { Icon } from '@shared/icon';
import { SegmentedControl, type SegmentOption } from '@shared/segmented-control';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import { SessionPreferencesStore } from '@core/settings/session-preferences-store';
import { CompareRow } from './compare-row';
import { CompareStore, type CompareCriterion, type CompareDirection } from './compare-store';

const DIALOG_WIDTH = 920;
const SECONDS = 1000;

/** Compares the folders of the two panes and turns the selection into one batch. */
@Component({
  selector: 'app-compare-dialog',
  imports: [DialogFrame, Icon, SegmentedControl, TranslatePipe, CompareRow],
  providers: [CompareStore],
  templateUrl: './compare-dialog.html',
  styleUrl: './compare-dialog.css',
})
export class CompareDialog {
  protected readonly store = inject(CompareStore);
  private readonly panels = inject(PanelsStore);
  private readonly toasts = inject(ToastStore);
  private readonly transfers = inject(TransfersStore);
  private readonly preferences = inject(SessionPreferencesStore);
  protected readonly width = DIALOG_WIDTH;

  protected readonly directions: SegmentOption<CompareDirection>[] = [
    { value: 'upload', label: 'Upload', icon: 'right' },
    { value: 'download', label: 'Download', icon: 'left' },
  ];
  protected readonly criteria: SegmentOption<CompareCriterion>[] = [
    { value: 'sizeOrDate', label: 'Size or date' },
    { value: 'size', label: 'Size' },
    { value: 'checksum', label: 'Checksum' },
  ];
  protected readonly shows: SegmentOption<'differences' | 'everything'>[] = [
    { value: 'differences', label: 'Differences' },
    { value: 'everything', label: 'Everything' },
  ];

  protected readonly subtitle = computed(() => {
    const session = this.store.session();
    const comparison = this.store.comparison();
    const home = this.transfers.home();
    const local = session ? session.localPath.replace(home, home ? '~' : '') : '';
    const where = session ? `${local} and ${session.name}:${session.remotePath}` : '';
    if (!comparison) {
      return where;
    }
    const seconds = (comparison.durationMilliseconds / SECONDS).toFixed(1);
    return `${where} · ${comparison.compared} files compared in ${seconds} s`;
  });
  protected readonly deleteLabel = computed(() =>
    this.store.direction() === 'download'
      ? 'Delete what is only on this computer'
      : 'Delete what is only on the server',
  );
  protected readonly footer = computed(() => {
    const totals = this.store.totals();
    const verb = this.store.direction() === 'download' ? 'to download' : 'to upload';
    const parts = [
      `${totals.transfers === 1 ? '1 file' : `${totals.transfers} files`} ${verb} · ${formatSize(totals.bytes, this.preferences.sizeUnits())}`,
    ];
    if (totals.deletions > 0) {
      parts.push(`${totals.deletions} to delete`);
    }
    return parts.join(' · ');
  });
  protected readonly nothingToDo = computed(() => {
    const totals = this.store.totals();
    return totals.transfers === 0 && totals.deletions === 0;
  });

  constructor() {
    void this.store.compare();
  }

  protected setShow(value: 'differences' | 'everything'): void {
    this.store.showAll.set(value === 'everything');
  }

  protected close(): void {
    this.panels.compareOpen.set(false);
  }

  protected async apply(): Promise<void> {
    try {
      const result = await this.store.apply();
      this.close();
      if (result && result.queued > 0) {
        this.panels.showTransfers('queued');
      }
    } catch (error) {
      this.toasts.show(readFailure(error).message, 'error');
    }
  }
}
