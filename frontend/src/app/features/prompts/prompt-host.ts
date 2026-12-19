import { Component, computed, inject } from '@angular/core';
import { PromptsStore } from '@core/prompts/prompts-store';
import { SessionPreferencesStore } from '@core/settings/session-preferences-store';
import { formatDate, formatSize } from '@shared/format';
import { CertificatePrompt } from './certificate-prompt';
import { ChangedHostKeyPrompt } from './changed-host-key-prompt';
import { CodePrompt } from './code-prompt';
import { ConflictPrompt } from './conflict-prompt';
import { HostKeyPrompt } from './host-key-prompt';
import type { PromptFact } from './prompt-facts';
import { SecretPrompt } from './secret-prompt';
import { SimplePrompt, type PromptButton } from './simple-prompt';

const PLAIN_BUTTONS: PromptButton[] = [
  { choice: 'cancel', label: 'Cancel', tone: 'ghost' },
  { choice: 'connectPlain', label: 'Connect without encryption', tone: 'danger' },
];
const REMOTE_CHANGED_BUTTONS: PromptButton[] = [
  { choice: 'cancel', label: 'Cancel', tone: 'ghost' },
  { choice: 'keepMineAsCopy', label: 'Keep mine as a copy' },
  { choice: 'overwrite', label: 'Overwrite', tone: 'danger' },
];
const UPLOAD_ON_SAVE_BUTTONS: PromptButton[] = [
  { choice: 'never', label: 'Never', tone: 'ghost' },
  { choice: 'once', label: 'Upload once' },
  { choice: 'always', label: 'Always', tone: 'primary' },
];

/** Shows the oldest question the backend waits on; the others wait their turn. */
@Component({
  selector: 'app-prompt-host',
  imports: [
    HostKeyPrompt,
    ChangedHostKeyPrompt,
    CertificatePrompt,
    SecretPrompt,
    CodePrompt,
    ConflictPrompt,
    SimplePrompt,
  ],
  template: `
    @if (prompts.current(); as prompt) {
      @switch (prompt.kind) {
        @case ('hostKey') {
          <app-host-key-prompt [prompt]="prompt" />
        }
        @case ('changedHostKey') {
          <app-changed-host-key-prompt [prompt]="prompt" />
        }
        @case ('certificate') {
          <app-certificate-prompt [prompt]="prompt" />
        }
        @case ('secret') {
          <app-secret-prompt [prompt]="prompt" />
        }
        @case ('code') {
          <app-code-prompt [prompt]="prompt" />
        }
        @case ('conflict') {
          <app-conflict-prompt [prompt]="prompt" />
        }
        @case ('plainConnection') {
          <app-simple-prompt
            [prompt]="prompt"
            fallbackMessage="This server does not offer TLS. Your password and files would travel unprotected."
            [facts]="hostFacts()"
            [buttons]="plainButtons"
          />
        }
        @case ('remoteChanged') {
          <app-simple-prompt
            [prompt]="prompt"
            fallbackMessage="Somebody changed the file on the server since you opened it."
            [facts]="remoteChangedFacts()"
            [buttons]="remoteChangedButtons"
          />
        }
        @case ('uploadOnSave') {
          <app-simple-prompt
            [prompt]="prompt"
            fallbackMessage="You saved the file. Upload it now?"
            [buttons]="uploadOnSaveButtons"
          />
        }
        @default {
          <app-simple-prompt [prompt]="prompt" [buttons]="defaultButtons()" />
        }
      }
    }
  `,
})
export class PromptHost {
  protected readonly prompts = inject(PromptsStore);
  private readonly preferences = inject(SessionPreferencesStore);
  protected readonly plainButtons = PLAIN_BUTTONS;
  protected readonly remoteChangedButtons = REMOTE_CHANGED_BUTTONS;
  protected readonly uploadOnSaveButtons = UPLOAD_ON_SAVE_BUTTONS;
  private readonly details = computed(() => this.prompts.current()?.details ?? {});

  protected readonly hostFacts = computed<PromptFact[]>(() => [
    { label: 'Host', value: `${this.details()['host'] ?? ''}:${this.details()['port'] ?? ''}` },
  ]);
  protected readonly remoteChangedFacts = computed<PromptFact[]>(() => {
    const details = this.details();
    const side = (size: string | undefined, modified: string | undefined) =>
      `${formatSize(Number(size ?? 0), this.preferences.sizeUnits())} · ${formatDate(modified)}`;
    return [
      { label: 'File', value: details['remotePath'] ?? '' },
      { label: 'When opened', value: side(details['openedSize'], details['openedModified']) },
      { label: 'Now', value: side(details['remoteSize'], details['remoteModified']), strong: true },
    ];
  });
  /** Buttons for a kind this window does not know: every choice, last one primary. */
  protected readonly defaultButtons = computed<PromptButton[]>(() =>
    (this.prompts.current()?.choices ?? ['cancel']).map((choice, index, all) => ({
      choice,
      label: choice,
      tone: index === all.length - 1 ? 'primary' : undefined,
    })),
  );
}
