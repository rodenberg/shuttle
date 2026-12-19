import { Component, computed, inject } from '@angular/core';
import { TransfersStore } from '@core/transfers/transfers-store';
import { Icon } from '@shared/icon';
import { SegmentedControl } from '@shared/segmented-control';
import { SelectMenu } from '@shared/select-menu';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import {
  CONCURRENCY_CHOICES,
  numberChoices,
  RETRY_CHOICES,
  speedOptions,
} from './transfer-options';

/** Transfers at once, speed limits, retries and the queue across launches. */
@Component({
  selector: 'app-transfer-queue-card',
  imports: [TranslatePipe, Icon, SegmentedControl, SelectMenu],
  template: `
    @if (transfers.preferences(); as values) {
      <h3 class="card-title">{{ 'Queue' | t }}</h3>
      <div class="card">
        <div class="row">
          <span class="row-text">
            <span class="row-label">{{ 'Transfers at once' | t }}</span>
            <span class="row-hint">{{
              'Across every connection. Each one opens its own connection to the server' | t
            }}</span>
          </span>
          <app-segmented-control
            [options]="concurrency()"
            [value]="'' + values.maximumConcurrent"
            (valueChange)="transfers.changePreferences({ maximumConcurrent: +$event })"
          />
        </div>
        <div class="row">
          <span class="row-text">
            <span class="row-label">{{ 'Speed limit' | t }}</span>
            <span class="row-hint">{{
              'Shared by all transfers. Also in the transfers panel' | t
            }}</span>
          </span>
          <span class="limits">
            <app-icon name="down" [size]="14" />
            <app-select-menu
              label="Download limit"
              [options]="downloadOptions()"
              [value]="values.downloadLimit"
              (valueChange)="transfers.setSpeedLimits(values.uploadLimit, $event)"
            />
            <app-icon name="up" [size]="14" />
            <app-select-menu
              label="Upload limit"
              [options]="uploadOptions()"
              [value]="values.uploadLimit"
              (valueChange)="transfers.setSpeedLimits($event, values.downloadLimit)"
            />
          </span>
        </div>
        <div class="row">
          <span class="row-text">
            <span class="row-label">{{ 'Retry a failed transfer' | t }}</span>
            <span class="row-hint">{{
              'Then it goes to the Failed tab, where it can be resumed' | t
            }}</span>
          </span>
          <app-segmented-control
            [options]="retries()"
            [value]="'' + values.retryCount"
            (valueChange)="transfers.changePreferences({ retryCount: +$event })"
          />
        </div>
        <label class="row">
          <span class="row-text">
            <span class="row-label">{{ 'Keep the queue between launches' | t }}</span>
            <span class="row-hint">{{ 'Unfinished transfers come back paused' | t }}</span>
          </span>
          <input
            type="checkbox"
            class="switch"
            [checked]="values.keepQueue"
            (change)="transfers.changePreferences({ keepQueue: $any($event.target).checked })"
          />
        </label>
        <label class="row">
          <span class="row-text">
            <span class="row-label">{{ 'Keep the computer awake' | t }}</span>
            <span class="row-hint">{{ 'No sleep while transfers run' | t }}</span>
          </span>
          <input
            type="checkbox"
            class="switch"
            [checked]="values.keepAwake"
            (change)="transfers.changePreferences({ keepAwake: $any($event.target).checked })"
          />
        </label>
      </div>
    }
  `,
  styleUrl: './settings-card.css',
  styles: `
    :host {
      display: block;
    }
    .limits {
      display: inline-flex;
      align-items: center;
      gap: var(--space-3);
      color: var(--color-text-subtle);
    }
  `,
})
export class TransferQueueCard {
  protected readonly transfers = inject(TransfersStore);
  protected readonly concurrency = computed(() =>
    numberChoices(
      CONCURRENCY_CHOICES,
      this.transfers.preferences()?.maximumConcurrent ?? CONCURRENCY_CHOICES[2],
    ),
  );
  protected readonly retries = computed(() => {
    const current = String(this.transfers.preferences()?.retryCount ?? 2);
    return RETRY_CHOICES.some((choice) => choice.value === current)
      ? RETRY_CHOICES
      : [...RETRY_CHOICES, { value: current, label: `${current} times` }];
  });
  protected readonly downloadOptions = computed(() =>
    speedOptions(this.transfers.preferences()?.downloadLimit ?? 0),
  );
  protected readonly uploadOptions = computed(() =>
    speedOptions(this.transfers.preferences()?.uploadLimit ?? 0),
  );
}
