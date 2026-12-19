import { Component, computed, inject, input, output } from '@angular/core';
import type { Transfer } from '@backend/domain';
import { SessionPreferencesStore } from '@core/settings/session-preferences-store';
import { secondsLeft, TransfersStore } from '@core/transfers/transfers-store';
import { formatDuration, formatSize, formatSpeed } from '@shared/format';
import { Icon } from '@shared/icon';
import { IconButton } from '@shared/icon-button';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import { destinationLabel, durationSeconds, progressText, transferName } from './transfer-labels';

const PERCENT = 100;

/** One transfer of the panel; its live progress updates only this row. */
@Component({
  selector: 'app-transfer-row',
  imports: [Icon, IconButton, TranslatePipe],
  host: { '[attr.data-status]': 'transfer().status' },
  templateUrl: './transfer-row.html',
  styleUrl: './transfer-row.css',
})
export class TransferRow {
  readonly transfer = input.required<Transfer>();
  readonly expanded = input(false);
  readonly toggled = output<void>();
  readonly showInPane = output<void>();

  private readonly store = inject(TransfersStore);
  private readonly preferences = inject(SessionPreferencesStore);

  protected readonly name = computed(() => transferName(this.transfer()));
  protected readonly destination = computed(() =>
    destinationLabel(this.transfer(), this.store.home()),
  );
  protected readonly arrow = computed(() =>
    this.transfer().direction === 'download' ? 'down' : 'up',
  );
  private readonly live = computed(() => this.store.progressOf(this.transfer()));
  protected readonly percent = computed(() => {
    const size = this.transfer().sizeBytes;
    return size > 0 ? Math.min(PERCENT, (this.live().transferredBytes / size) * PERCENT) : 0;
  });
  protected readonly progress = computed(() =>
    progressText(
      this.live().transferredBytes,
      this.transfer().sizeBytes,
      this.preferences.sizeUnits(),
    ),
  );
  protected readonly speed = computed(() =>
    formatSpeed(this.live().bytesPerSecond, this.preferences.sizeUnits()),
  );
  protected readonly timeLeft = computed(() =>
    formatDuration(
      secondsLeft(
        this.transfer().sizeBytes,
        this.live().transferredBytes,
        this.live().bytesPerSecond,
      ),
    ),
  );
  protected readonly size = computed(() =>
    formatSize(this.transfer().sizeBytes, this.preferences.sizeUnits()),
  );
  protected readonly took = computed(() => {
    const seconds = durationSeconds(this.transfer().startedAt, this.transfer().finishedAt);
    return seconds === undefined ? '' : formatDuration(seconds);
  });
  protected readonly attempts = computed(() => {
    const count = this.transfer().attempts;
    return count === 1 ? '1 attempt' : `${count} attempts`;
  });

  protected pause(): void {
    void this.store.pause(this.transfer().id);
  }

  protected resume(): void {
    void this.store.resume(this.transfer().id);
  }

  protected retry(): void {
    void this.store.retry(this.transfer().id);
  }

  protected cancel(): void {
    void this.store.cancel(this.transfer().id);
  }

  protected dismiss(): void {
    void this.store.dismiss(this.transfer().id);
  }

  protected moveToTop(): void {
    void this.store.moveToTop(this.transfer().id);
  }
}
