import { Component, inject, signal } from '@angular/core';
import { ApplicationService } from '@backend/app';
import { SessionPreferencesStore } from '@core/settings/session-preferences-store';
import { inDesktopHost } from '@core/runtime/desktop-host';
import { SegmentedControl, type SegmentOption } from '@shared/segmented-control';
import { TranslatePipe } from '@shared/i18n/translate-pipe';

const DOUBLE_CLICK_OPTIONS: SegmentOption<string>[] = [
  { value: 'transfer', label: 'Transfer' },
  { value: 'edit', label: 'Edit' },
  { value: 'nothing', label: 'Nothing' },
];

const SIZE_OPTIONS: SegmentOption<string>[] = [
  { value: 'decimal', label: '1 MB = 1,000 KB' },
  { value: 'binary', label: '1 MiB = 1,024 KiB' },
];

/** Tabs at launch, browsing, the log and what this build is. */
@Component({
  selector: 'app-general-settings',
  imports: [TranslatePipe, SegmentedControl],
  template: `
    <section>
      <h3 class="card-title">{{ 'Tabs and browsing' | t }}</h3>
      <div class="card">
        <label class="row">
          <span class="row-text">
            <span class="row-label">{{ 'Restore tabs at launch' | t }}</span>
            <span class="row-hint">{{
              'The tabs of last time come back, disconnected; each connects when selected' | t
            }}</span>
          </span>
          <input
            type="checkbox"
            class="switch"
            [checked]="values().restoreTabs"
            (change)="change({ restoreTabs: check($event) })"
          />
        </label>
        <div class="row">
          <span class="row-text">
            <span class="row-label">{{ 'Double click on a file' | t }}</span>
            <span class="row-hint">{{
              'Transfer it to the folder of the other pane, open it for editing, or nothing' | t
            }}</span>
          </span>
          <app-segmented-control
            [options]="doubleClickOptions"
            [value]="values().doubleClickAction"
            (valueChange)="change({ doubleClickAction: $event })"
          />
        </div>
        <div class="row">
          <span class="row-text">
            <span class="row-label">{{ 'Size units' | t }}</span>
            <span class="row-hint">{{ 'Decimal as Finder shows them, or binary' | t }}</span>
          </span>
          <app-segmented-control
            [options]="sizeOptions"
            [value]="values().sizeUnits"
            (valueChange)="change({ sizeUnits: $event })"
          />
        </div>
        <label class="row">
          <span class="row-text">
            <span class="row-label">{{ 'Show hidden files' | t }}</span>
            <span class="row-hint">{{
              'Names starting with a dot. The button of each pane changes it too' | t
            }}</span>
          </span>
          <input
            type="checkbox"
            class="switch"
            [checked]="values().showHidden"
            (change)="change({ showHidden: check($event) })"
          />
        </label>
      </div>
    </section>
    <section>
      <h3 class="card-title">{{ 'Log' | t }}</h3>
      <div class="card">
        <label class="row">
          <span class="row-text">
            <span class="row-label">{{ 'Write the protocol log to a file' | t }}</span>
            <span class="row-hint">{{
              'Commands and answers, never secrets, in the logs folder: 10 MB per file, 7 files' | t
            }}</span>
          </span>
          <input
            type="checkbox"
            class="switch"
            [checked]="values().writeLogsToFile"
            (change)="change({ writeLogsToFile: check($event) })"
          />
        </label>
      </div>
    </section>
    <section>
      <h3 class="card-title">{{ 'About' | t }}</h3>
      <div class="card">
        <div class="row">
          <span class="row-text"
            ><span class="row-label">{{ 'Version' | t }}</span></span
          >
          <span class="monospace">{{ about().version }}</span>
        </div>
        <div class="row">
          <span class="row-text">
            <span class="row-label">{{ 'Data folder' | t }}</span>
            <span class="row-hint monospace">{{ about().dataDirectory }}</span>
          </span>
        </div>
      </div>
    </section>
  `,
  styleUrls: ['./settings-section.css', './settings-card.css'],
})
export class GeneralSettings {
  private readonly preferences = inject(SessionPreferencesStore);
  protected readonly values = this.preferences.values;
  protected readonly doubleClickOptions = DOUBLE_CLICK_OPTIONS;
  protected readonly sizeOptions = SIZE_OPTIONS;
  protected readonly about = signal({ version: 'development', dataDirectory: '' });

  constructor() {
    if (inDesktopHost()) {
      void ApplicationService.About().then((about) => this.about.set(about));
    }
  }

  protected change(partial: Parameters<SessionPreferencesStore['change']>[0]): void {
    void this.preferences.change(partial);
  }

  protected check(event: Event): boolean {
    return (event.target as HTMLInputElement).checked;
  }
}
