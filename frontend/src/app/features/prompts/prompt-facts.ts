import { Component, inject, input } from '@angular/core';
import { ToastStore } from '@core/notifications/toast-store';
import { IconButton } from '@shared/icon-button';
import { TranslatePipe } from '@shared/i18n/translate-pipe';

/** One fact of a prompt; copyable ones get a copy button. */
export interface PromptFact {
  label: string;
  value: string;
  strong?: boolean;
  copyable?: boolean;
}

/** A framed list of labelled values in mono, such as host key fingerprints. */
@Component({
  selector: 'app-prompt-facts',
  imports: [IconButton, TranslatePipe],
  template: `
    <dl>
      @for (fact of facts(); track fact.label) {
        @if (fact.value) {
          <dt>{{ fact.label | t }}</dt>
          <dd [class.strong]="fact.strong">
            <span>{{ fact.value }}</span>
            @if (fact.copyable) {
              <app-icon-button icon="copy" label="Copy" [size]="13" (pressed)="copy(fact.value)" />
            }
          </dd>
        }
      }
    </dl>
  `,
  styles: `
    dl {
      display: grid;
      grid-template-columns: max-content minmax(0, 1fr);
      gap: var(--space-3) var(--space-7);
      margin: 0;
      padding: var(--space-5) var(--space-6);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-md);
      background: var(--color-field);
      font-family: var(--font-mono);
      font-size: var(--text-sm);
    }
    dt {
      color: var(--color-text-subtle);
    }
    dd {
      display: flex;
      align-items: center;
      gap: var(--space-3);
      margin: 0;
      color: var(--color-text);
      word-break: break-all;
    }
    dd.strong {
      color: var(--color-text-strong);
      font-weight: 600;
    }
  `,
})
export class PromptFacts {
  readonly facts = input.required<PromptFact[]>();
  private readonly toasts = inject(ToastStore);

  protected async copy(value: string): Promise<void> {
    try {
      await navigator.clipboard.writeText(value);
      this.toasts.show('Copied', 'success');
    } catch {
      this.toasts.show('Could not copy', 'error');
    }
  }
}
