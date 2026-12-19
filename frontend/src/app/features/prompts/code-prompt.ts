import { Component, computed, inject, input, signal } from '@angular/core';
import type { Prompt } from '@backend/domain';
import { PromptsStore } from '@core/prompts/prompts-store';
import { DialogFrame } from '@shared/dialog-frame';
import { Autofocus } from '@shared/autofocus';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import { PROMPT_STYLES } from './prompt-styles';

/** A keyboard-interactive question of the server, such as a Duo or authenticator code. */
@Component({
  selector: 'app-code-prompt',
  imports: [DialogFrame, Autofocus, TranslatePipe],
  template: `
    <app-dialog-frame
      [title]="prompt().title || ('The server asks a question' | t)"
      [width]="460"
      (closed)="cancel()"
    >
      <form (submit)="submit($event)">
        @if (details()['instruction']; as instruction) {
          <p class="message">{{ instruction }}</p>
        }
        <label class="field">
          <span class="field-label">{{ details()['question'] || ('Code' | t) }}</span>
          <input
            class="text-input"
            autofocus
            autocomplete="one-time-code"
            [type]="details()['echo'] === 'true' ? 'text' : 'password'"
            [value]="value()"
            (input)="value.set($any($event.target).value)"
          />
        </label>
        <button type="submit" hidden></button>
      </form>
      <ng-container dialog-footer>
        <button type="button" class="button" (click)="cancel()">{{ 'Cancel' | t }}</button>
        <button type="button" class="button primary" data-save (click)="send()">
          {{ 'Continue' | t }}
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
  `,
})
export class CodePrompt {
  readonly prompt = input.required<Prompt>();
  private readonly prompts = inject(PromptsStore);
  protected readonly value = signal('');
  protected readonly details = computed(() => this.prompt().details ?? {});

  protected submit(event: Event): void {
    event.preventDefault();
    this.send();
  }

  protected send(): void {
    void this.prompts.answer(this.prompt(), { choice: 'continue', value: this.value() });
  }

  protected cancel(): void {
    void this.prompts.answer(this.prompt(), { choice: 'cancel' });
  }
}
