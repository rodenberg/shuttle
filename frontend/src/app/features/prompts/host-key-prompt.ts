import { Component, computed, inject, input } from '@angular/core';
import type { Prompt } from '@backend/domain';
import { PromptsStore } from '@core/prompts/prompts-store';
import { DialogFrame } from '@shared/dialog-frame';
import { Autofocus } from '@shared/autofocus';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import { PromptFacts, type PromptFact } from './prompt-facts';
import { PromptNote } from './prompt-note';
import { PROMPT_STYLES } from './prompt-styles';

/** A server seen for the first time: its key fingerprints, to check before trusting. */
@Component({
  selector: 'app-host-key-prompt',
  imports: [DialogFrame, Autofocus, TranslatePipe, PromptFacts, PromptNote],
  template: `
    <app-dialog-frame [title]="title()" [width]="600" (closed)="answer('cancel')">
      <p class="message">
        {{
          'This server has never been seen on this computer. Check its key before you send it a password.'
            | t
        }}
      </p>
      <app-prompt-facts [facts]="facts()" />
      <app-prompt-note>
        {{ 'Ask the administrator of the server for its fingerprint, or run' | t }}
        <code>ssh-keygen -lf /etc/ssh/ssh_host_{{ keyName() }}_key.pub</code>
        {{
          'on it. Trusting adds the key to ~/.ssh/known_hosts, so ssh in a terminal trusts it too.'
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
        <button type="button" class="button primary" autofocus (click)="answer('trust')">
          {{ 'Trust and connect' | t }}
        </button>
      </ng-container>
    </app-dialog-frame>
  `,
  styles: PROMPT_STYLES,
})
export class HostKeyPrompt {
  readonly prompt = input.required<Prompt>();
  private readonly prompts = inject(PromptsStore);
  private readonly details = computed(() => this.prompt().details ?? {});
  protected readonly title = computed(
    () => this.prompt().title || `First connection to ${this.details()['host'] ?? ''}`,
  );
  protected readonly keyName = computed(() =>
    (this.details()['keyType'] ?? 'ed25519').replace(/^ssh-/, '').replace(/^ecdsa.*/, 'ecdsa'),
  );
  protected readonly facts = computed<PromptFact[]>(() => {
    const details = this.details();
    return [
      { label: 'Host', value: `${details['host'] ?? ''}:${details['port'] ?? ''}` },
      { label: 'Key type', value: details['keyType'] ?? '' },
      { label: 'SHA256', value: details['fingerprintSha256'] ?? '', strong: true, copyable: true },
      { label: 'MD5', value: details['fingerprintMd5'] ?? '' },
    ];
  });

  protected answer(choice: string): void {
    void this.prompts.answer(this.prompt(), { choice });
  }
}
