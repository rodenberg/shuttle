import { Component, inject } from '@angular/core';
import { TransfersStore } from '@core/transfers/transfers-store';
import { SegmentedControl, type SegmentOption } from '@shared/segmented-control';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import { NumberField } from './number-field';

const MEBIBYTE = 1024 * 1024;
const MINIMUM_PART_MEBIBYTES = 5;
const MAXIMUM_PART_MEBIBYTES = 5 * 1024;
const MAXIMUM_PART_CONCURRENCY = 16;
const HOUR = 3600;
const DAY = 24 * HOUR;

const EXPIRY_OPTIONS: SegmentOption<string>[] = [
  { value: String(HOUR), label: '1 hour' },
  { value: String(DAY), label: '1 day' },
  { value: String(7 * DAY), label: '7 days' },
];

/** Multipart uploads and share links of S3 connections. */
@Component({
  selector: 'app-s3-settings',
  imports: [TranslatePipe, SegmentedControl, NumberField],
  template: `
    @if (transfers.preferences(); as values) {
      <section>
        <h3 class="card-title">{{ 'Multipart uploads' | t }}</h3>
        <div class="card">
          <div class="row">
            <span class="row-text">
              <span class="row-label">{{ 'Multipart threshold' | t }}</span>
              <span class="row-hint">{{
                'Files this size or larger go up in parts, and can resume' | t
              }}</span>
            </span>
            <app-number-field
              label="Multipart threshold"
              unit="MiB"
              [minimum]="limits.minimumPart"
              [maximum]="limits.maximumPart"
              [value]="mebibytes(values.multipartThreshold)"
              (changed)="transfers.changePreferences({ multipartThreshold: $event * mebibyte })"
            />
          </div>
          <div class="row">
            <span class="row-text">
              <span class="row-label">{{ 'Part size' | t }}</span>
              <span class="row-hint">{{
                'At least 5 MiB. It grows when a file would need more than 10,000 parts' | t
              }}</span>
            </span>
            <app-number-field
              label="Part size"
              unit="MiB"
              [minimum]="limits.minimumPart"
              [maximum]="limits.maximumPart"
              [value]="mebibytes(values.partSize)"
              (changed)="transfers.changePreferences({ partSize: $event * mebibyte })"
            />
          </div>
          <div class="row">
            <span class="row-text"
              ><span class="row-label">{{ 'Parts at once' | t }}</span
              ><span class="row-hint">{{ 'For each file' | t }}</span></span
            >
            <app-number-field
              label="Parts at once"
              [minimum]="1"
              [maximum]="limits.partConcurrency"
              [value]="values.partConcurrency"
              (changed)="transfers.changePreferences({ partConcurrency: $event })"
            />
          </div>
          <label class="row">
            <span class="row-text">
              <span class="row-label">{{ 'Clean up failed uploads' | t }}</span>
              <span class="row-hint">{{
                'Remove the parts of an upload that failed for good, so they stop costing money' | t
              }}</span>
            </span>
            <input
              type="checkbox"
              class="switch"
              [checked]="values.abortFailedUploads"
              (change)="
                transfers.changePreferences({ abortFailedUploads: $any($event.target).checked })
              "
            />
          </label>
        </div>
      </section>
      <section>
        <h3 class="card-title">{{ 'Share links' | t }}</h3>
        <div class="card">
          <div class="row">
            <span class="row-text">
              <span class="row-label">{{ 'Share link expiry' | t }}</span>
              <span class="row-hint">{{
                'The default of the inspector. Signature V4 links last 7 days at most' | t
              }}</span>
            </span>
            <app-segmented-control
              [options]="expiryOptions"
              [value]="'' + values.shareLinkSeconds"
              (valueChange)="transfers.changePreferences({ shareLinkSeconds: +$event })"
            />
          </div>
        </div>
      </section>
    }
  `,
  styleUrls: ['./settings-section.css', './settings-card.css'],
})
export class S3Settings {
  protected readonly transfers = inject(TransfersStore);
  protected readonly mebibyte = MEBIBYTE;
  protected readonly expiryOptions = EXPIRY_OPTIONS;
  protected readonly limits = {
    minimumPart: MINIMUM_PART_MEBIBYTES,
    maximumPart: MAXIMUM_PART_MEBIBYTES,
    partConcurrency: MAXIMUM_PART_CONCURRENCY,
  };

  constructor() {
    void this.transfers.loadPreferences();
  }

  protected mebibytes(bytes: number): number {
    return Math.round(bytes / MEBIBYTE);
  }
}
