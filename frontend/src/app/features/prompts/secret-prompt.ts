import { Component, computed, inject, input, signal } from '@angular/core';
import type { Prompt } from '@backend/domain';
import { PromptsStore } from '@core/prompts/prompts-store';
import { DialogFrame } from '@shared/dialog-frame';
import { Autofocus } from '@shared/autofocus';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import { PROMPT_STYLES } from './prompt-styles';

/** A password, key passphrase or secret access key the connection needs. */
@Component({
  selector: 'app-secret-prompt',
  imports: [DialogFrame, Autofocus, TranslatePipe],
  template: `
    <app-dialog-frame [title]="title()" [width]="460" (closed)="cancel()">
      <form (submit)="submit($event)">
        <p class="message">{{ prompt().message || (purposeText() | t) }}</p>
        <label class="field">
          <span class="field-label">{{ fieldLabel() | t }}</span>
          <input
            class="text-input"
            type="password"
            autofocus
            autocomplete="off"
            [value]="value()"
            (input)="value.set($any($event.target).value)"
          />
        </label>
        <label class="remember">
          <input
            type="checkbox"
            [checked]="remember()"
            (change)="remember.set($any($event.target).checked)"
          />
          {{ 'Keep it in the Keychain' | t }}
        </label>
        <button type="submit" hidden></button>
      </form>
      <ng-container dialog-footer>
        <button type="button" class="button" (click)="cancel()">{{ 'Cancel' | t }}</button>
        <button
          type="button"
          class="button primary"
          data-save
          [disabled]="!value()"
          (click)="send()"
        >
          {{ 'Connect' | t }}
        </button>
      </ng-container>
    </app-dialog-frame>
  `,
  styles: `
    ${PROMPT_STYLES}
    form {
      display: flex;
      flex-direction: column;
      gap: var(--space-5);
    }
    .remember {
      display: flex;
      align-items: center;
      gap: var(--space-3);
      color: var(--color-text-muted);
    }
  `,
})
export class SecretPrompt {
  readonly prompt = input.required<Prompt>();
  private readonly prompts = inject(PromptsStore);
  protected readonly value = signal('');
  protected readonly remember = signal(true);
  private readonly details = computed(() => this.prompt().details ?? {});
  private readonly purpose = computed(() => this.details()['purpose'] ?? 'password');
  protected readonly fieldLabel = computed(() => {
    switch (this.purpose()) {
      case 'passphrase':
        return 'Passphrase';
      case 'secretAccessKey':
        return 'Secret access key';
    }
    return 'Password';
  });
  protected readonly title = computed(() => {
    const details = this.details();
    if (this.prompt().title) {
      return this.prompt().title;
    }
    switch (this.purpose()) {
      case 'passphrase':
        return `Passphrase of ${details['keyFile'] ?? 'the key'}`;
      case 'secretAccessKey':
        return `Secret of ${details['accessKeyId'] ?? 'the access key'}`;
    }
    return `Password of ${details['user'] ? details['user'] + '@' : ''}${details['host'] ?? ''}`;
  });
  protected readonly purposeText = computed(() => {
    switch (this.purpose()) {
      case 'passphrase':
        return 'The key file is protected by a passphrase.';
      case 'secretAccessKey':
        return 'The secret access key of this connection is not saved.';
    }
    return 'The server asks for a password.';
  });

  protected submit(event: Event): void {
    event.preventDefault();
    this.send();
  }

  protected send(): void {
    if (this.value()) {
      void this.prompts.answer(this.prompt(), {
        choice: 'continue',
        value: this.value(),
        remember: this.remember(),
      });
    }
  }

  protected cancel(): void {
    void this.prompts.answer(this.prompt(), { choice: 'cancel' });
  }
}
