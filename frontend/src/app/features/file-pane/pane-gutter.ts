import { Component, computed, inject, input } from '@angular/core';
import type { Session } from '@backend/domain';
import { ActivePaneStore } from '@core/workspace/active-pane-store';
import { IconButton } from '@shared/icon-button';
import { PaneActions } from './pane-actions';

/**
 * The strip between the panes with Upload and Download buttons, so the app
 * is usable without knowing that drag and drop works.
 */
@Component({
  selector: 'app-pane-gutter',
  imports: [IconButton],
  template: `
    <app-icon-button
      icon="right"
      label="Upload the selection"
      [disabled]="!canUpload()"
      (pressed)="upload()"
    />
    <app-icon-button
      icon="left"
      label="Download the selection"
      [disabled]="!canDownload()"
      (pressed)="download()"
    />
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      align-items: center;
      justify-content: center;
      gap: var(--space-4);
      width: 28px;
    }
    app-icon-button {
      border: 1px solid var(--color-border);
      border-radius: var(--radius-md);
      background: var(--color-surface);
    }
  `,
})
export class PaneGutter {
  readonly session = input.required<Session>();
  private readonly panes = inject(ActivePaneStore);
  private readonly actions = inject(PaneActions);
  private readonly local = computed(() => this.panes.pane(this.session().id, 'local'));
  private readonly remote = computed(() => this.panes.pane(this.session().id, 'remote'));
  private readonly connected = computed(() => this.session().state === 'connected');
  protected readonly canUpload = computed(
    () => this.connected() && (this.local()?.selectedEntries().length ?? 0) > 0,
  );
  protected readonly canDownload = computed(
    () => this.connected() && (this.remote()?.selectedEntries().length ?? 0) > 0,
  );

  protected upload(): void {
    const pane = this.local();
    if (pane) {
      void this.actions.transfer(pane, pane.selectedEntries());
    }
  }

  protected download(): void {
    const pane = this.remote();
    if (pane) {
      void this.actions.transfer(pane, pane.selectedEntries());
    }
  }
}
