import { Component, inject } from '@angular/core';
import { TransfersStore } from '@core/transfers/transfers-store';
import { SelectMenu } from '@shared/select-menu';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import { NumberField } from './number-field';
import { SkipPatternsEditor } from './skip-patterns-editor';
import { CONFLICT_POLICIES } from './transfer-options';
import { TransferQueueCard } from './transfer-queue-card';

const MAXIMUM_HISTORY_DAYS = 3650;

/** The queue, existing files and the safety of the transfers. */
@Component({
  selector: 'app-transfer-settings',
  imports: [TranslatePipe, SelectMenu, NumberField, SkipPatternsEditor, TransferQueueCard],
  template: `
    <app-transfer-queue-card />
    @if (transfers.preferences(); as values) {
      <section>
        <h3 class="card-title">{{ 'When a file is already there' | t }}</h3>
        <div class="card">
          <div class="row">
            <span class="row-text"
              ><span class="row-label">{{ 'Uploads' | t }}</span></span
            >
            <app-select-menu
              label="Uploads"
              [options]="policies"
              [value]="values.uploadConflict"
              (valueChange)="transfers.changePreferences({ uploadConflict: $event })"
            />
          </div>
          <div class="row">
            <span class="row-text"
              ><span class="row-label">{{ 'Downloads' | t }}</span></span
            >
            <app-select-menu
              label="Downloads"
              [options]="policies"
              [value]="values.downloadConflict"
              (valueChange)="transfers.changePreferences({ downloadConflict: $event })"
            />
          </div>
        </div>
      </section>
      <section>
        <h3 class="card-title">{{ 'Safety' | t }}</h3>
        <div class="card">
          <label class="row">
            <span class="row-text">
              <span class="row-label">{{ 'Upload under a temporary name' | t }}</span>
              <span class="row-hint">{{
                'The file gets its real name once it is complete, so a half upload never replaces a good file'
                  | t
              }}</span>
            </span>
            <input
              type="checkbox"
              class="switch"
              [checked]="values.temporaryName"
              (change)="transfers.changePreferences({ temporaryName: $any($event.target).checked })"
            />
          </label>
          <label class="row">
            <span class="row-text">
              <span class="row-label">{{ 'Check files after transfer' | t }}</span>
              <span class="row-hint">{{
                'Size always. Checksum where the server gives one: S3 always, SFTP and FTP when supported'
                  | t
              }}</span>
            </span>
            <input
              type="checkbox"
              class="switch"
              [checked]="values.verify"
              (change)="transfers.changePreferences({ verify: $any($event.target).checked })"
            />
          </label>
          <label class="row">
            <span class="row-text"
              ><span class="row-label">{{ 'Keep modification times' | t }}</span></span
            >
            <input
              type="checkbox"
              class="switch"
              [checked]="values.preserveTimes"
              (change)="transfers.changePreferences({ preserveTimes: $any($event.target).checked })"
            />
          </label>
          <div class="row">
            <span class="row-text">
              <span class="row-label">{{ 'Skip these files' | t }}</span>
              <span class="row-hint">{{
                'One pattern per entry, matched on the name. A file picked by itself is always sent'
                  | t
              }}</span>
            </span>
            <app-skip-patterns-editor
              [patterns]="values.skipPatterns ?? []"
              (changed)="transfers.changePreferences({ skipPatterns: $event })"
            />
          </div>
          <div class="row">
            <span class="row-text">
              <span class="row-label">{{ 'Keep finished transfers for' | t }}</span>
              <span class="row-hint">{{
                'Older finished and canceled transfers leave the list at launch' | t
              }}</span>
            </span>
            <app-number-field
              label="Days"
              unit="days"
              [minimum]="1"
              [maximum]="maximumHistoryDays"
              [value]="values.historyDays"
              (changed)="transfers.changePreferences({ historyDays: $event })"
            />
          </div>
        </div>
      </section>
    }
  `,
  styleUrls: ['./settings-section.css', './settings-card.css'],
})
export class TransferSettings {
  protected readonly transfers = inject(TransfersStore);
  protected readonly policies = CONFLICT_POLICIES;
  protected readonly maximumHistoryDays = MAXIMUM_HISTORY_DAYS;

  constructor() {
    void this.transfers.loadPreferences();
  }
}
