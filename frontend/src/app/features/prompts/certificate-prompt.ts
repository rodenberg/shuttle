import { Component, computed, inject, input } from '@angular/core';
import type { Prompt } from '@backend/domain';
import { PromptsStore } from '@core/prompts/prompts-store';
import { formatDate } from '@shared/format';
import { DialogFrame } from '@shared/dialog-frame';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import { PromptFacts, type PromptFact } from './prompt-facts';
import { PromptNote } from './prompt-note';
import { PROMPT_STYLES } from './prompt-styles';

/** A TLS certificate that failed the checks (FTP, a self-hosted S3). */
@Component({
  selector: 'app-certificate-prompt',
  imports: [DialogFrame, TranslatePipe, PromptFacts, PromptNote],
  template: `
    <app-dialog-frame [title]="title()" [width]="600" (closed)="answer('cancel')">
      <p class="message">
        {{ prompt().message || ('The certificate of this server could not be checked.' | t) }}
      </p>
      @if (details()['problem']; as problem) {
        <app-prompt-note icon="warning" tone="danger">{{ problem }}</app-prompt-note>
      }
      <app-prompt-facts [facts]="facts()" />
      <app-prompt-note>
        {{
          'Self-hosted servers often use a certificate of their own. Trust it only if you know this server; trusted certificates are listed in Settings, Security.'
            | t
        }}
      </app-prompt-note>
      <ng-container dialog-footer>
        <button type="button" class="button ghost" (click)="answer('cancel')">
          {{ 'Cancel' | t }}
        </button>
        <span class="spacer"></span>
        <button type="button" class="button" (click)="answer('connectOnce')">
          {{ 'Connect once' | t }}
        </button>
        <button type="button" class="button primary" (click)="answer('trust')">
          {{ 'Always trust' | t }}
        </button>
      </ng-container>
    </app-dialog-frame>
  `,
  styles: PROMPT_STYLES,
})
export class CertificatePrompt {
  readonly prompt = input.required<Prompt>();
  private readonly prompts = inject(PromptsStore);
  protected readonly details = computed(() => this.prompt().details ?? {});
  protected readonly title = computed(
    () => this.prompt().title || `Untrusted certificate of ${this.details()['host'] ?? ''}`,
  );
  protected readonly facts = computed<PromptFact[]>(() => {
    const details = this.details();
    const valid = details['validFrom']
      ? `${formatDate(details['validFrom'])} to ${formatDate(details['validUntil'])}`
      : '';
    return [
      { label: 'Host', value: `${details['host'] ?? ''}:${details['port'] ?? ''}` },
      { label: 'Subject', value: details['subject'] ?? '' },
      { label: 'Issuer', value: details['issuer'] ?? '' },
      { label: 'Valid', value: valid },
      { label: 'SHA256', value: details['fingerprintSha256'] ?? '', strong: true, copyable: true },
    ];
  });

  protected answer(choice: string): void {
    void this.prompts.answer(this.prompt(), { choice });
  }
}
