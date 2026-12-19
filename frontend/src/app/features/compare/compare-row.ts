import { Component, computed, inject, input, output } from '@angular/core';
import type { Row, Side } from '@backend/features/compare';
import { SessionPreferencesStore } from '@core/settings/session-preferences-store';
import { formatDate, formatSize } from '@shared/format';
import { Icon } from '@shared/icon';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import { actionLabel } from './compare-summary';

/** One file of a comparison: checkbox, path, both sides and the action. */
@Component({
  selector: 'app-compare-row',
  imports: [Icon, TranslatePipe],
  host: { '[attr.data-action]': 'row().action', '[class.deleting]': 'deleting()' },
  template: `
    <input
      type="checkbox"
      [checked]="checked()"
      [disabled]="!actionable()"
      (change)="toggled.emit()"
    />
    <span class="path" [title]="row().relativePath">{{ row().relativePath }}</span>
    <span class="side">{{ describe(row().local) | t }}</span>
    <app-icon class="sign" [name]="sign()" [size]="14" />
    <span class="side">{{ describe(row().remote) | t }}</span>
    <span class="chip">{{ label() | t }}</span>
  `,
  styles: `
    :host {
      display: grid;
      grid-template-columns:
        24px minmax(160px, 2fr) minmax(130px, 1.4fr) 24px minmax(130px, 1.4fr)
        110px;
      align-items: center;
      gap: var(--space-4);
      height: 38px;
      padding: 0 var(--space-5);
      border-top: 1px solid var(--color-border);
      font-size: var(--text-sm);
    }
    .path {
      overflow: hidden;
      color: var(--color-text-strong);
      font-family: var(--font-mono);
      text-overflow: ellipsis;
      white-space: nowrap;
    }
    .side {
      color: var(--color-text-muted);
      white-space: nowrap;
    }
    .sign {
      color: var(--color-accent);
    }
    :host([data-action='onlyDestination']) .sign,
    :host([data-action='same']) .sign {
      color: var(--color-text-subtle);
    }
    :host(.deleting) .path,
    :host(.deleting) .sign {
      color: var(--color-danger);
    }
    .chip {
      justify-self: start;
      padding: 1px var(--space-4);
      border-radius: 999px;
      background: var(--color-active);
      color: var(--color-text-muted);
      font-size: var(--text-xs);
    }
    :host([data-action='new']) .chip {
      background: color-mix(in srgb, var(--color-success) 16%, transparent);
      color: var(--color-success);
    }
    :host([data-action='changed']) .chip {
      background: color-mix(in srgb, var(--color-info) 16%, transparent);
      color: var(--color-info);
    }
    :host(.deleting) .chip {
      background: color-mix(in srgb, var(--color-danger) 16%, transparent);
      color: var(--color-danger);
    }
  `,
})
export class CompareRow {
  readonly row = input.required<Row>();
  readonly checked = input(false);
  readonly direction = input('upload');
  readonly deleteOnlyDestination = input(false);
  readonly toggled = output<void>();
  private readonly preferences = inject(SessionPreferencesStore);

  protected readonly actionable = computed(() => {
    const action = this.row().action;
    return (
      action === 'new' ||
      action === 'changed' ||
      (action === 'onlyDestination' && this.deleteOnlyDestination())
    );
  });
  protected readonly deleting = computed(
    () => this.row().action === 'onlyDestination' && this.deleteOnlyDestination() && this.checked(),
  );
  protected readonly label = computed(() =>
    this.deleting() ? 'Delete' : actionLabel(this.row().action, this.direction()),
  );
  protected readonly sign = computed(() => {
    if (!this.actionable() || (this.row().action === 'onlyDestination' && !this.checked())) {
      return this.row().action === 'same' ? 'check' : 'prohibit';
    }
    if (this.deleting()) {
      return 'trash';
    }
    return this.direction() === 'download' ? 'left' : 'right';
  });

  protected describe(side: Side): string {
    return side.present
      ? `${formatSize(side.size, this.preferences.sizeUnits())} · ${formatDate(side.modifiedAt)}`
      : 'not there';
  }
}
