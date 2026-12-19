import { Component, input } from '@angular/core';
import type { TestResult } from '@backend/features/connections';
import { Icon, type IconName } from '@shared/icon';
import { TranslatePipe } from '@shared/i18n/translate-pipe';

const LEVEL_ICONS: Record<string, IconName> = {
  success: 'passed',
  warning: 'warning',
  error: 'failed',
};
const CHECK_ICONS: Record<string, IconName> = {
  passed: 'check',
  warning: 'warning',
  failed: 'close',
};

/** What a connection test found, as a green, amber or red note. */
@Component({
  selector: 'app-test-result',
  imports: [Icon, TranslatePipe],
  host: { '[attr.data-level]': 'result().level', role: 'status' },
  template: `
    <app-icon class="level" [name]="levelIcon(result().level)" [size]="16" />
    <div class="text">
      <p class="summary">
        <strong>{{ result().summary | t }}</strong>
        <span class="muted"> · {{ result().durationMilliseconds }} ms</span>
      </p>
      <ul>
        @for (check of result().checks ?? []; track $index) {
          <li [attr.data-status]="check.status">
            <app-icon [name]="checkIcon(check.status)" [size]="12" />
            <span class="label">{{ check.label | t }}</span>
            <span class="detail">{{ check.detail }}</span>
          </li>
        }
      </ul>
    </div>
  `,
  styles: `
    :host {
      display: flex;
      gap: var(--space-4);
      padding: var(--space-4) var(--space-5);
      border: 1px solid var(--tone);
      border-radius: var(--radius-md);
      background: color-mix(in srgb, var(--tone) 10%, transparent);
      --tone: var(--color-success);
    }
    :host([data-level='warning']) {
      --tone: var(--color-warning);
    }
    :host([data-level='error']) {
      --tone: var(--color-danger);
    }
    .level {
      color: var(--tone);
      margin-top: 2px;
    }
    .text {
      min-width: 0;
    }
    .summary {
      margin: 0 0 var(--space-2);
      color: var(--color-text-strong);
    }
    .muted {
      color: var(--color-text-subtle);
    }
    ul {
      margin: 0;
      padding: 0;
      list-style: none;
      font-size: var(--text-sm);
    }
    li {
      display: flex;
      gap: var(--space-3);
      align-items: baseline;
      color: var(--color-text-muted);
    }
    li[data-status='failed'] app-icon {
      color: var(--color-danger);
    }
    li[data-status='warning'] app-icon {
      color: var(--color-warning);
    }
    li[data-status='passed'] app-icon {
      color: var(--color-success);
    }
    .label {
      flex: none;
      color: var(--color-text);
      font-weight: 500;
    }
    .detail {
      overflow-wrap: anywhere;
    }
  `,
})
export class TestResultNote {
  readonly result = input.required<TestResult>();
  protected levelIcon(level: string): IconName {
    return LEVEL_ICONS[level] ?? 'info';
  }
  protected checkIcon(status: string): IconName {
    return CHECK_ICONS[status] ?? 'info';
  }
}
