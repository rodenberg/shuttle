import { Component, computed, inject, input } from '@angular/core';
import type { Prompt } from '@backend/domain';
import { ConfirmationStore } from '@core/dialogs/confirmation-store';
import { PromptsStore } from '@core/prompts/prompts-store';
import { DialogFrame } from '@shared/dialog-frame';
import { Autofocus } from '@shared/autofocus';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import { PromptFacts, type PromptFact } from './prompt-facts';
import { PromptNote } from './prompt-note';
import { PROMPT_STYLES } from './prompt-styles';

/**
 * The host key differs from the saved one: a red warning. Cancel is the
 * default; replacing the saved key asks a second time.
 */
@Component({
  selector: 'app-changed-host-key-prompt',
  imports: [DialogFrame, Autofocus, TranslatePipe, PromptFacts, PromptNote],
  template: `
    <app-dialog-frame class="danger" [title]="title()" [width]="620" (closed)="cancel()">
      <app-prompt-note icon="shieldWarning" tone="danger">
        {{
          'The key of this server is not the one saved on this computer. Somebody may be pretending to be the server to read your password and files. It may also be a reinstalled server: ask its administrator before you go on.'
            | t
        }}
      </app-prompt-note>
      <app-prompt-facts [facts]="facts()" />
      <ng-container dialog-footer>
        <button type="button" class="button danger" (click)="replace()">
          {{ 'Replace the saved key' | t }}
        </button>
        <span class="spacer"></span>
        <button type="button" class="button primary" autofocus (click)="cancel()">
          {{ 'Cancel' | t }}
        </button>
      </ng-container>
    </app-dialog-frame>
  `,
  styles: `
    ${PROMPT_STYLES}
    :host ::ng-deep app-dialog-frame.danger .panel {
      border-color: color-mix(in srgb, var(--color-danger) 55%, transparent);
    }
    :host ::ng-deep app-dialog-frame.danger h2 {
      color: var(--color-danger);
    }
  `,
})
export class ChangedHostKeyPrompt {
  readonly prompt = input.required<Prompt>();
  private readonly prompts = inject(PromptsStore);
  private readonly confirmations = inject(ConfirmationStore);
  private readonly details = computed(() => this.prompt().details ?? {});
  protected readonly title = computed(
    () => this.prompt().title || `The key of ${this.details()['host'] ?? ''} changed`,
  );
  protected readonly facts = computed<PromptFact[]>(() => {
    const details = this.details();
    const saved = details['knownHostsFile']
      ? `${details['knownHostsFile']}${details['knownHostsLine'] ? ':' + details['knownHostsLine'] : ''}`
      : '';
    return [
      { label: 'Host', value: `${details['host'] ?? ''}:${details['port'] ?? ''}` },
      { label: 'Key type', value: details['keyType'] ?? '' },
      { label: 'Saved key', value: details['oldFingerprintSha256'] ?? '' },
      {
        label: 'New key',
        value: details['newFingerprintSha256'] ?? '',
        strong: true,
        copyable: true,
      },
      { label: 'Saved in', value: saved },
    ];
  });

  protected cancel(): void {
    void this.prompts.answer(this.prompt(), { choice: 'cancel' });
  }

  protected async replace(): Promise<void> {
    const confirmed = await this.confirmations.ask({
      title: 'Replace the saved key?',
      message:
        'Only do this if the administrator of the server confirmed the new fingerprint. The old key is removed from ~/.ssh/known_hosts.',
      confirmLabel: 'Replace and connect',
      tone: 'danger',
    });
    void this.prompts.answer(this.prompt(), { choice: confirmed ? 'replace' : 'cancel' });
  }
}
