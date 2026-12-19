import { Component, computed, inject } from '@angular/core';
import { TransfersStore } from '@core/transfers/transfers-store';
import { Icon } from '@shared/icon';
import { TranslatePipe } from '@shared/i18n/translate-pipe';

/** Offers to resume or clear the transfers brought back from last time. */
@Component({
  selector: 'app-resume-banner',
  imports: [Icon, TranslatePipe],
  template: `
    @if (count() > 0) {
      <app-icon name="history" [size]="14" />
      <span class="text">{{ text() | t }}</span>
      <button type="button" class="button small primary" (click)="store.resumeAll()">
        {{ 'Resume all' | t }}
      </button>
      <button type="button" class="button small" (click)="store.clearRestored()">
        {{ 'Clear' | t }}
      </button>
    }
  `,
  styles: `
    :host:not(:empty) {
      display: flex;
      align-items: center;
      gap: var(--space-4);
      padding: var(--space-3) var(--space-6);
      border-bottom: 1px solid var(--color-border);
      background: var(--color-accent-soft);
      color: var(--color-text);
      font-size: var(--text-sm);
    }
    .text {
      flex: 1;
    }
  `,
})
export class ResumeBanner {
  protected readonly store = inject(TransfersStore);
  protected readonly count = computed(() => this.store.summary().restored);
  protected readonly text = computed(() =>
    this.count() === 1 ? '1 transfer from last time.' : `${this.count()} transfers from last time.`,
  );
}
