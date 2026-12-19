import { Component, computed, inject, input } from '@angular/core';
import { SessionPreferencesStore } from '@core/settings/session-preferences-store';
import { formatSize } from '@shared/format';
import { Icon } from '@shared/icon';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import type { PaneStore } from './pane-store';

/** The bottom of a pane: counts, the selection, free space or the state of a paged listing. */
@Component({
  selector: 'app-pane-footer',
  imports: [TranslatePipe, Icon],
  template: `
    <span>{{ count() }}</span>
    @if (selectedCount() > 0) {
      <span>{{ selectedText() }}</span>
    }
    @if (pane().filter()) {
      <span class="muted">{{ 'filtered' | t }}</span>
    }
    <span class="spacer"></span>
    @if (paged()) {
      @if (pane().nextToken()) {
        <button type="button" class="more" (click)="pane().loadMore()">
          {{ 'More available, load the next page' | t }}
        </button>
      } @else {
        <span class="muted">{{ 'Listing complete' | t }} · {{ requestsText() }}</span>
      }
      @if (pane().session()?.localHidden) {
        <span class="muted"
          ><app-icon name="upload" [size]="12" /> {{ 'Drop files here to upload' | t }}</span
        >
      }
    } @else if (pane().freeSpace() >= 0) {
      <span class="muted">{{ freeText() }}</span>
    }
  `,
  styles: `
    :host {
      display: flex;
      align-items: center;
      gap: var(--space-6);
      height: 32px;
      padding: 0 var(--space-6);
      border-top: 1px solid var(--color-border);
      color: var(--color-text-muted);
      font-size: var(--text-sm);
      white-space: nowrap;
    }
    .spacer {
      flex: 1;
    }
    .muted {
      display: inline-flex;
      align-items: center;
      gap: var(--space-2);
      color: var(--color-text-subtle);
    }
    .more {
      border: 0;
      background: none;
      color: var(--color-accent);
      cursor: pointer;
      font-size: var(--text-sm);
    }
  `,
})
export class PaneFooter {
  readonly pane = input.required<PaneStore>();
  private readonly preferences = inject(SessionPreferencesStore);

  protected readonly paged = computed(
    () => this.pane().isRemote() && !!this.pane().session()?.capabilities.paged,
  );
  protected readonly selectedCount = computed(() => this.pane().selectedEntries().length);
  protected readonly count = computed(() => {
    const total = this.pane().visible().length;
    const noun = total === 1 ? 'item' : 'items';
    return this.paged()
      ? `${total.toLocaleString('en-US')} ${noun} loaded`
      : `${total.toLocaleString('en-US')} ${noun}`;
  });
  protected readonly selectedText = computed(() => {
    const entries = this.pane().selectedEntries();
    const bytes = entries.reduce((sum, entry) => sum + (entry.kind === 'file' ? entry.size : 0), 0);
    return `${entries.length} selected · ${formatSize(bytes, this.preferences.sizeUnits())}`;
  });
  protected readonly freeText = computed(
    () => `${formatSize(this.pane().freeSpace(), this.preferences.sizeUnits())} free`,
  );
  protected readonly requestsText = computed(() => {
    const requests = this.pane().requests();
    return requests === 1 ? '1 request' : `${requests} requests`;
  });
}
