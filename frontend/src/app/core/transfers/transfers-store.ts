import { computed, inject, Injectable, signal } from '@angular/core';
import type {
  BatchFinishedEvent,
  Transfer,
  TransferSummary,
  TransfersProgressEvent,
} from '@backend/domain';
import { Service as TransfersService, type Preferences } from '@backend/features/transfers';
import { Service as SessionsService } from '@backend/features/sessions';
import { ToastStore } from '@core/notifications/toast-store';
import { inDesktopHost } from '@core/runtime/desktop-host';
import { FIXTURE_TRANSFERS } from '@core/runtime/fixtures';
import { onRuntimeEvent } from '@core/runtime/runtime-events';
import { PanelsStore, type TransfersTab } from '@core/workspace/panels-store';

/** Statuses listed by each tab of the panel. */
export const TAB_STATUSES: Record<TransfersTab, string[]> = {
  active: ['active'],
  queued: ['queued', 'paused'],
  finished: ['finished', 'skipped', 'canceled'],
  failed: ['failed'],
};

/** How many rows a tab lists; the lists are virtual past this. */
const LIST_LIMIT = 2000;
const RELOAD_DELAY_MILLISECONDS = 300;

/** Live progress of one active transfer. */
export interface LiveProgress {
  transferredBytes: number;
  bytesPerSecond: number;
}

/** The defaults of the backend, for the interface outside the desktop window. */
const MEBIBYTE = 1024 * 1024;
const DEFAULT_PREFERENCES: Preferences = {
  maximumConcurrent: 4,
  downloadLimit: 0,
  uploadLimit: 0,
  retryCount: 2,
  retryDelaySeconds: 5,
  keepQueue: true,
  uploadConflict: 'ask',
  downloadConflict: 'overwriteIfNewer',
  temporaryName: true,
  verify: true,
  preserveTimes: true,
  skipPatterns: ['.DS_Store', 'Thumbs.db', '.git'],
  keepAwake: true,
  historyDays: 30,
  multipartThreshold: 64 * MEBIBYTE,
  partSize: 16 * MEBIBYTE,
  partConcurrency: 4,
  abortFailedUploads: true,
  shareLinkSeconds: 86400,
};

const EMPTY_SUMMARY: TransferSummary = {
  active: 0,
  queued: 0,
  paused: 0,
  failed: 0,
  finished: 0,
  uploadBytesPerSecond: 0,
  downloadBytesPerSecond: 0,
  restored: 0,
};

/**
 * Holds the transfers of each tab, merges the live progress into a signal
 * per transfer, and the summary of the queue.
 */
@Injectable({ providedIn: 'root' })
export class TransfersStore {
  readonly lists = signal<Record<TransfersTab, Transfer[]>>({
    active: [],
    queued: [],
    finished: [],
    failed: [],
  });
  readonly summary = signal<TransferSummary>(EMPTY_SUMMARY);
  /** Live progress by transfer, updated at most 10 times a second. */
  readonly progress = signal<Record<string, LiveProgress>>({});
  readonly preferences = signal<Preferences | undefined>(undefined);
  /** The last finished batch, for a toast. */
  readonly lastBatch = signal<BatchFinishedEvent | undefined>(undefined);
  /** The home folder, shown as ~ in local paths. */
  readonly home = signal('');
  private readonly toasts = inject(ToastStore);
  private readonly panels = inject(PanelsStore);

  /** The transfers that run or wait, by local or remote path, for the panes. */
  readonly inFlightByPath = computed(() => {
    const byPath = new Map<string, Transfer>();
    for (const transfer of [...this.lists().active, ...this.lists().queued]) {
      byPath.set(transfer.localPath, transfer);
      byPath.set(transfer.remotePath, transfer);
    }
    return byPath;
  });

  private reloadTimer: ReturnType<typeof setTimeout> | undefined;

  constructor() {
    onRuntimeEvent<TransfersProgressEvent>('transfers:progress', (event) =>
      this.mergeProgress(event),
    );
    onRuntimeEvent<Transfer>('transfer:changed', () => this.scheduleReload());
    onRuntimeEvent<TransferSummary>('transfers:summary', (summary) => {
      const previous = this.summary();
      this.summary.set(summary);
      if (countsChanged(previous, summary)) {
        this.scheduleReload();
      }
    });
    onRuntimeEvent<BatchFinishedEvent>('batch:finished', (event) => {
      this.lastBatch.set(event);
      this.announceBatch(event);
      this.scheduleReload();
    });
    void this.reload();
    void this.loadPreferences();
    if (inDesktopHost()) {
      void SessionsService.LocalHome().then((home) => this.home.set(home));
    }
  }

  /** Tells in a toast when a batch ended with failures. */
  private announceBatch(event: BatchFinishedEvent): void {
    if (event.failed === 0) {
      return;
    }
    const total = event.finished + event.failed;
    this.toasts.show(
      `${event.finished} of ${total} files done with ${event.connectionName}, ${event.failed} failed`,
      'error',
      { label: 'Show', run: () => this.panels.showTransfers('failed') },
    );
  }

  async reload(): Promise<void> {
    if (!inDesktopHost()) {
      this.lists.set({
        active: FIXTURE_TRANSFERS.filter((transfer) => transfer.status === 'active'),
        queued: FIXTURE_TRANSFERS.filter((transfer) => transfer.status === 'queued'),
        finished: [],
        failed: FIXTURE_TRANSFERS.filter((transfer) => transfer.status === 'failed'),
      });
      this.summary.set({
        ...EMPTY_SUMMARY,
        active: 1,
        queued: 1,
        failed: 1,
        uploadBytesPerSecond: 5_100_000,
      });
      return;
    }
    const tabs = Object.keys(TAB_STATUSES) as TransfersTab[];
    const lists = await Promise.all(
      tabs.map((tab) =>
        TransfersService.Transfers({ statuses: TAB_STATUSES[tab], limit: LIST_LIMIT }),
      ),
    );
    const next = { active: [], queued: [], finished: [], failed: [] } as Record<
      TransfersTab,
      Transfer[]
    >;
    tabs.forEach((tab, index) => (next[tab] = lists[index] ?? []));
    this.lists.set(next);
    this.summary.set(await TransfersService.Summary());
  }

  async loadPreferences(): Promise<void> {
    if (inDesktopHost()) {
      this.preferences.set(await TransfersService.Preferences());
    } else if (!this.preferences()) {
      this.preferences.set(DEFAULT_PREFERENCES);
    }
  }

  async changePreferences(partial: Partial<Preferences>): Promise<void> {
    const current = this.preferences();
    if (!current) {
      return;
    }
    const next = { ...current, ...partial };
    this.preferences.set(next);
    if (inDesktopHost()) {
      await TransfersService.SetPreferences(next);
    }
  }

  async setSpeedLimits(upload: number, download: number): Promise<void> {
    if (inDesktopHost()) {
      await TransfersService.SetSpeedLimits({ upload, download });
    }
    await this.loadPreferences();
  }

  progressOf(transfer: Transfer): LiveProgress {
    return (
      this.progress()[transfer.id] ?? {
        transferredBytes: transfer.transferredBytes,
        bytesPerSecond: 0,
      }
    );
  }

  pause = (identifier: string) => this.act(() => TransfersService.Pause(identifier));
  resume = (identifier: string) => this.act(() => TransfersService.Resume(identifier));
  retry = (identifier: string) => this.act(() => TransfersService.Retry(identifier));
  cancel = (identifier: string) => this.act(() => TransfersService.Cancel(identifier));
  dismiss = (identifier: string) => this.act(() => TransfersService.Dismiss(identifier));
  moveToTop = (identifier: string) => this.act(() => TransfersService.MoveToTop(identifier));
  pauseAll = () => this.act(() => TransfersService.PauseAll());
  resumeAll = () => this.act(() => TransfersService.ResumeAll());
  clearFinished = () => this.act(() => TransfersService.ClearFinished());
  clearFailed = () => this.act(() => TransfersService.ClearFailed());
  retryAllFailed = () => this.act(() => TransfersService.RetryAllFailed());
  clearRestored = () => this.act(() => TransfersService.ClearRestored());

  private async act(call: () => Promise<void>): Promise<void> {
    if (inDesktopHost()) {
      await call();
    }
    this.scheduleReload();
  }

  private mergeProgress(event: TransfersProgressEvent): void {
    const next: Record<string, LiveProgress> = {};
    for (const item of event.transfers ?? []) {
      next[item.id] = {
        transferredBytes: item.transferredBytes,
        bytesPerSecond: item.bytesPerSecond,
      };
    }
    this.progress.set(next);
  }

  private scheduleReload(): void {
    clearTimeout(this.reloadTimer);
    this.reloadTimer = setTimeout(() => void this.reload(), RELOAD_DELAY_MILLISECONDS);
  }
}

function countsChanged(previous: TransferSummary, next: TransferSummary): boolean {
  return (
    previous.active !== next.active ||
    previous.queued !== next.queued ||
    previous.paused !== next.paused ||
    previous.failed !== next.failed ||
    previous.finished !== next.finished
  );
}

/** Time left in seconds from the remaining bytes and the speed. */
export function secondsLeft(
  sizeBytes: number,
  transferredBytes: number,
  bytesPerSecond: number,
): number {
  if (bytesPerSecond <= 0) {
    return Number.POSITIVE_INFINITY;
  }
  return Math.max(0, sizeBytes - transferredBytes) / bytesPerSecond;
}
