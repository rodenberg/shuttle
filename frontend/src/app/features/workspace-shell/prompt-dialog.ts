import { Component, ElementRef, inject, viewChild } from '@angular/core';
import { PromptStore } from '@core/dialogs/prompt-store';
import { DialogFrame } from '@shared/dialog-frame';
import { Autofocus } from '@shared/autofocus';
import { TranslatePipe } from '@shared/i18n/translate-pipe';

/** Asks the pending question of the prompt store. */
@Component({
  selector: 'app-prompt-dialog',
  imports: [TranslatePipe, DialogFrame, Autofocus],
  template: `
    @if (prompts.pending(); as pending) {
      <app-dialog-frame [title]="pending.title" [width]="440" (closed)="prompts.answer(undefined)">
        <form
          id="prompt"
          (submit)="
            $event.preventDefault();
            prompts.answer(field.value, option()?.nativeElement?.checked ?? false)
          "
        >
          <label class="field">
            <span class="field-label">{{ pending.label | t }}</span>
            <input
              #field
              class="text-input monospace"
              autofocus
              spellcheck="false"
              [placeholder]="pending.placeholder ?? ''"
              [value]="pending.initialValue ?? ''"
            />
          </label>
          @if (pending.option; as promptOption) {
            <label class="option">
              <input #option type="checkbox" class="switch" />
              <span>
                <span class="option-label">{{ promptOption.label | t }}</span>
                @if (promptOption.hint) {
                  <span class="field-hint">{{ promptOption.hint | t }}</span>
                }
              </span>
            </label>
          }
        </form>
        <ng-container dialog-footer>
          <button type="button" class="button" (click)="prompts.answer(undefined)">
            {{ 'Cancel' | t }}
          </button>
          <button type="submit" form="prompt" class="button primary" data-save>
            {{ pending.confirmLabel | t }}
          </button>
        </ng-container>
      </app-dialog-frame>
    }
  `,
  styles: `
    form {
      display: flex;
      flex-direction: column;
      gap: var(--space-5);
    }
    .option {
      display: flex;
      align-items: flex-start;
      gap: var(--space-4);
    }
    .option input {
      margin-top: 1px;
    }
    .option > span {
      display: flex;
      flex-direction: column;
      gap: var(--space-1);
    }
    .option-label {
      color: var(--color-text-strong);
    }
  `,
})
export class PromptDialog {
  protected readonly option = viewChild<ElementRef<HTMLInputElement>>('option');
  protected readonly prompts = inject(PromptStore);
}
