import { Component, inject, signal } from '@angular/core';
import { ApplicationService } from '@backend/app';
import { Service as EditingService, type Preferences } from '@backend/features/editing';
import { ToastStore } from '@core/notifications/toast-store';
import { inDesktopHost } from '@core/runtime/desktop-host';
import { SegmentedControl, type SegmentOption } from '@shared/segmented-control';
import { TranslatePipe } from '@shared/i18n/translate-pipe';

const UPLOAD_OPTIONS: SegmentOption<string>[] = [
  { value: 'ask', label: 'Ask the first time' },
  { value: 'always', label: 'Always' },
  { value: 'never', label: 'Never' },
];

const APPLICATIONS_FOLDER = '/Applications';
const EDITS_FOLDER = '/runtime/edits';

/** The editor remote files open in, and when they go back up. */
@Component({
  selector: 'app-editing-settings',
  imports: [TranslatePipe, SegmentedControl],
  template: `
    <div class="card">
      <div class="row">
        <span class="row-text">
          <span class="row-label">{{ 'Editor' | t }}</span>
          <span class="row-hint">{{
            'An application or a command. Empty uses the default application of each file type' | t
          }}</span>
        </span>
        <span class="editor">
          <input
            #field
            class="text-input monospace"
            spellcheck="false"
            [placeholder]="'System default' | t"
            [value]="values().editor"
            (change)="change({ editor: field.value.trim() })"
          />
          <button type="button" class="button" (click)="choose()">{{ 'Choose…' | t }}</button>
        </span>
      </div>
      <div class="row">
        <span class="row-text">
          <span class="row-label">{{ 'Upload on save' | t }}</span>
          <span class="row-hint">{{
            'Each save of the local copy uploads it again. A file changed on the server meanwhile is never overwritten without asking'
              | t
          }}</span>
        </span>
        <app-segmented-control
          [options]="uploadOptions"
          [value]="values().uploadOnSave"
          (valueChange)="change({ uploadOnSave: $event })"
        />
      </div>
      <div class="row">
        <span class="row-text">
          <span class="row-label">{{ 'Temporary copies' | t }}</span>
          <span class="row-hint">{{
            'Removed when the session closes, and at the next launch' | t
          }}</span>
          <span class="row-hint monospace">{{ editsFolder() }}</span>
        </span>
      </div>
    </div>
  `,
  styleUrl: './settings-card.css',
  styles: `
    :host {
      display: block;
    }
    .editor {
      display: flex;
      gap: var(--space-3);
    }
    .editor input {
      width: 260px;
    }
  `,
})
export class EditingSettings {
  private readonly toasts = inject(ToastStore);
  protected readonly uploadOptions = UPLOAD_OPTIONS;
  protected readonly values = signal<Preferences>({ editor: '', uploadOnSave: 'ask' });
  protected readonly editsFolder = signal('');

  constructor() {
    if (inDesktopHost()) {
      void EditingService.Preferences().then((values) => this.values.set(values));
      void ApplicationService.About().then((about) =>
        this.editsFolder.set(about.dataDirectory + EDITS_FOLDER),
      );
    }
  }

  protected async choose(): Promise<void> {
    if (!inDesktopHost()) {
      return;
    }
    const path = await ApplicationService.ChooseFile('Choose an editor', APPLICATIONS_FOLDER);
    if (path) {
      await this.change({ editor: path });
    }
  }

  protected async change(partial: Partial<Preferences>): Promise<void> {
    const next = { ...this.values(), ...partial };
    this.values.set(next);
    if (!inDesktopHost()) {
      return;
    }
    try {
      await EditingService.SetPreferences(next);
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }
}
