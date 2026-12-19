import { Component, computed, inject, input } from '@angular/core';
import type { Prompt } from '@backend/domain';
import { PromptsStore } from '@core/prompts/prompts-store';
import { DialogFrame } from '@shared/dialog-frame';
import { Autofocus } from '@shared/autofocus';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import { PromptFacts, type PromptFact } from './prompt-facts';
import { PROMPT_STYLES } from './prompt-styles';

/** A button of a simple prompt. */
export interface PromptButton {
  choice: string;
  label: string;
  tone?: 'primary' | 'danger' | 'ghost';
}

/**
 * A prompt that only shows a message, some facts and buttons: plain
 * connection, remote file changed, upload on save.
 */
@Component({
  selector: 'app-simple-prompt',
  imports: [DialogFrame, Autofocus, TranslatePipe, PromptFacts],
  template: `
    <app-dialog-frame [title]="prompt().title" [width]="520" (closed)="answer('cancel')">
      <p class="message">{{ message() | t }}</p>
      @if (facts().length > 0) {
        <app-prompt-facts [facts]="facts()" />
      }
      <ng-container dialog-footer>
        @for (button of buttons(); track button.choice; let last = $last) {
          @if (button.tone === 'ghost') {
            <button type="button" class="button ghost" (click)="answer(button.choice)">
              {{ button.label | t }}
            </button>
            <span class="spacer"></span>
          } @else if (last) {
            <button
              type="button"
              class="button"
              autofocus
              [class.primary]="button.tone === 'primary'"
              [class.danger]="button.tone === 'danger'"
              (click)="answer(button.choice)"
            >
              {{ button.label | t }}
            </button>
          } @else {
            <button
              type="button"
              class="button"
              [class.primary]="button.tone === 'primary'"
              [class.danger]="button.tone === 'danger'"
              (click)="answer(button.choice)"
            >
              {{ button.label | t }}
            </button>
          }
        }
      </ng-container>
    </app-dialog-frame>
  `,
  styles: PROMPT_STYLES,
})
export class SimplePrompt {
  readonly prompt = input.required<Prompt>();
  readonly fallbackMessage = input('');
  readonly facts = input<PromptFact[]>([]);
  readonly buttons = input.required<PromptButton[]>();
  private readonly prompts = inject(PromptsStore);
  protected readonly message = computed(() => this.prompt().message || this.fallbackMessage());

  protected answer(choice: string): void {
    void this.prompts.answer(this.prompt(), { choice });
  }
}
