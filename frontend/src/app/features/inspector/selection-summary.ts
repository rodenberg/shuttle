import { Component, computed, inject } from '@angular/core';
import { SessionPreferencesStore } from '@core/settings/session-preferences-store';
import { PaneActions } from '@features/file-pane/pane-actions';
import { PaneFileActions } from '@features/file-pane/pane-file-actions';
import { isFolder } from '@features/file-pane/pane-sorting';
import { formatSize } from '@shared/format';
import { Icon } from '@shared/icon';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import { InspectorStore } from './inspector-store';

/** Several entries selected: their count, total size and the actions that apply to all. */
@Component({
  selector: 'app-selection-summary',
  imports: [Icon, TranslatePipe],
  template: `
    <div class="title">
      <app-icon name="copy" [size]="28" />
      <div>
        <strong>{{ count() }} {{ 'selected' | t }}</strong>
        <span>{{ total() }}</span>
      </div>
    </div>
    <div class="actions">
      <button type="button" class="button small" (click)="transfer()">
        <app-icon [name]="remote() ? 'download' : 'upload'" [size]="13" />
        {{ (remote() ? 'Download' : 'Upload') | t }}
      </button>
      <button type="button" class="button small" (click)="copyPaths()">
        {{ 'Copy paths' | t }}
      </button>
      <button type="button" class="button small danger" (click)="remove()">
        {{ 'Delete' | t }}
      </button>
    </div>
  `,
  styleUrl: './inspector.css',
  styles: `
    :host {
      border-top: 0;
    }
    .title {
      display: flex;
      align-items: center;
      gap: var(--space-5);
      color: var(--color-accent);
    }
    .title div {
      display: grid;
    }
    .title strong {
      color: var(--color-text-strong);
    }
    .title span {
      color: var(--color-text-subtle);
      font-size: var(--text-sm);
    }
  `,
})
export class SelectionSummary {
  private readonly inspector = inject(InspectorStore);
  private readonly preferences = inject(SessionPreferencesStore);
  private readonly actions = inject(PaneActions);
  private readonly files = inject(PaneFileActions);
  protected readonly remote = computed(() => !!this.inspector.pane()?.isRemote());
  protected readonly count = computed(() => this.inspector.entries().length);
  protected readonly total = computed(() => {
    const entries = this.inspector.entries();
    const folders = entries.filter((entry) => isFolder(entry)).length;
    const bytes = entries.reduce((sum, entry) => sum + (isFolder(entry) ? 0 : entry.size), 0);
    const size = formatSize(bytes, this.preferences.sizeUnits());
    return folders > 0
      ? `${size} in files, ${folders} ${folders === 1 ? 'folder' : 'folders'}`
      : size;
  });

  protected transfer(): void {
    const pane = this.inspector.pane();
    if (pane) {
      void this.actions.transfer(pane, this.inspector.entries());
    }
  }

  protected copyPaths(): void {
    const pane = this.inspector.pane();
    if (pane) {
      void this.files.copyPaths(pane);
    }
  }

  protected remove(): void {
    const pane = this.inspector.pane();
    if (pane) {
      void this.files.delete(pane);
    }
  }
}
