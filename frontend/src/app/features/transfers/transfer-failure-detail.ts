import { Component, computed, inject, input, output } from '@angular/core';
import type { Transfer } from '@backend/domain';
import { ToastStore } from '@core/notifications/toast-store';
import { SessionPreferencesStore } from '@core/settings/session-preferences-store';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import { failureExplanation, failureReport, keptExplanation } from './transfer-labels';

/** The expanded part of a failed transfer: what happened and the last protocol lines. */
@Component({
  selector: 'app-transfer-failure-detail',
  imports: [TranslatePipe],
  template: `
    <div class="text">
      <h4>{{ 'What happened' | t }}</h4>
      <p>{{ explanation() }} {{ kept() }}</p>
      @if (transfer().failureMessage) {
        <p class="message">{{ transfer().failureMessage }}</p>
      }
      <div class="buttons">
        <button type="button" class="button small" (click)="copy()">
          {{ 'Copy the details' | t }}
        </button>
        <button type="button" class="button small" (click)="showInPane.emit()">
          {{
            (transfer().direction === 'download'
              ? 'Show in the local pane'
              : 'Show in the remote pane'
            ) | t
          }}
        </button>
      </div>
    </div>
    @if (lines().length > 0) {
      <pre
        class="log"
      >@for (line of lines(); track $index) {<span [class.error]="isError(line)">{{ line }}</span>
}</pre>
    }
  `,
  styles: `
    :host {
      display: grid;
      grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
      gap: var(--space-6);
      padding: var(--space-5) var(--space-6) var(--space-6) 64px;
      border-bottom: 1px solid var(--color-border);
      background: var(--color-background);
    }
    h4 {
      margin: 0 0 var(--space-3);
      color: var(--color-text-strong);
      font-size: var(--text-base);
    }
    p {
      margin: 0 0 var(--space-4);
      color: var(--color-text-muted);
      line-height: 1.5;
    }
    .message {
      font-family: var(--font-mono);
      font-size: var(--text-xs);
    }
    .buttons {
      display: flex;
      gap: var(--space-4);
    }
    .log {
      margin: 0;
      padding: var(--space-5);
      overflow: auto;
      max-height: 180px;
      border: 1px solid var(--color-border);
      border-radius: var(--radius-md);
      background: var(--color-field);
      color: var(--color-text-muted);
      font-family: var(--font-mono);
      font-size: var(--text-xs);
      line-height: 1.7;
      white-space: pre-wrap;
    }
    .error {
      color: var(--color-danger);
    }
  `,
})
export class TransferFailureDetail {
  readonly transfer = input.required<Transfer>();
  readonly showInPane = output<void>();
  private readonly toasts = inject(ToastStore);
  private readonly preferences = inject(SessionPreferencesStore);

  protected readonly explanation = computed(() =>
    failureExplanation(this.transfer(), this.preferences.sizeUnits()),
  );
  protected readonly kept = computed(() =>
    keptExplanation(this.transfer(), this.preferences.sizeUnits()),
  );
  protected readonly lines = computed(() =>
    (this.transfer().failureDetail || '').split('\n').filter((line) => line.trim() !== ''),
  );

  protected isError(line: string): boolean {
    return /\b(4\d\d|5\d\d)\b|error|refused|denied|failed|timed out|reset/i.test(line);
  }

  protected async copy(): Promise<void> {
    try {
      await navigator.clipboard.writeText(failureReport(this.transfer()));
      this.toasts.show('Copied the details', 'success');
    } catch {
      this.toasts.show('Could not copy the details', 'error');
    }
  }
}
