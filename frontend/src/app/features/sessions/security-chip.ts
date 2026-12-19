import { Component, computed, input, signal } from '@angular/core';
import type { Session } from '@backend/domain';
import { Icon } from '@shared/icon';
import { TranslatePipe } from '@shared/i18n/translate-pipe';

/** The security of a session: host key, TLS version, or "Not encrypted" in red. Click shows details. */
@Component({
  selector: 'app-security-chip',
  imports: [Icon, TranslatePipe],
  host: { '(document:keydown.escape)': 'open.set(false)' },
  template: `
    <button
      type="button"
      class="chip"
      [class.insecure]="session().insecure"
      (click)="open.set(!open())"
    >
      <app-icon [name]="session().insecure ? 'lockOpen' : 'lock'" [size]="13" />
      {{ text() | t }}
    </button>
    @if (open()) {
      <div class="backdrop" (click)="open.set(false)"></div>
      <div class="details" role="dialog">
        <strong>{{ (session().insecure ? 'Not encrypted' : 'Connection security') | t }}</strong>
        <p>{{ session().securityDetail || session().security }}</p>
        @if (session().insecure) {
          <p class="warning">
            {{ 'Your password and files travel unprotected on this connection.' | t }}
          </p>
        }
        @if (session().temporaryCredentials) {
          <p>{{ 'This connection uses temporary credentials, which expire on their own.' | t }}</p>
        }
      </div>
    }
  `,
  styles: `
    :host {
      position: relative;
    }
    .chip {
      display: inline-flex;
      align-items: center;
      gap: var(--space-3);
      height: 26px;
      padding: 0 var(--space-5);
      border: 1px solid var(--color-border);
      border-radius: 999px;
      background: var(--color-surface);
      color: var(--color-text-muted);
      font-size: var(--text-sm);
      cursor: pointer;
      white-space: nowrap;
    }
    .chip.insecure {
      border-color: var(--color-danger);
      color: var(--color-danger);
    }
    .backdrop {
      position: fixed;
      inset: 0;
      z-index: 40;
    }
    .details {
      position: absolute;
      top: calc(100% + 6px);
      right: 0;
      z-index: 41;
      width: 320px;
      padding: var(--space-5) var(--space-6);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-lg);
      background: var(--color-surface-raised);
      box-shadow: var(--shadow-overlay);
      color: var(--color-text);
      font-size: var(--text-sm);
      white-space: normal;
      word-break: break-word;
    }
    p {
      margin: var(--space-3) 0 0;
      font-family: var(--font-mono);
    }
    .warning {
      color: var(--color-danger);
      font-family: var(--font-sans);
    }
  `,
})
export class SecurityChip {
  readonly session = input.required<Session>();
  protected readonly open = signal(false);
  protected readonly text = computed(() =>
    this.session().insecure ? 'Not encrypted' : this.session().security || 'Secure',
  );
}
