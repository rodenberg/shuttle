import { computed, Injectable, signal } from '@angular/core';
import type { Prompt, PromptAnswer, PromptResolvedEvent } from '@backend/domain';
import { Service as PromptsService } from '@backend/features/prompts';
import { inDesktopHost } from '@core/runtime/desktop-host';
import { onRuntimeEvent } from '@core/runtime/runtime-events';

/** Holds the questions the backend waits on; one shows at a time. */
@Injectable({ providedIn: 'root' })
export class PromptsStore {
  readonly pending = signal<Prompt[]>([]);
  readonly current = computed(() => this.pending()[0]);

  constructor() {
    onRuntimeEvent<Prompt>('prompt:requested', (prompt) =>
      this.pending.update((prompts) =>
        prompts.some((existing) => existing.id === prompt.id) ? prompts : [...prompts, prompt],
      ),
    );
    onRuntimeEvent<PromptResolvedEvent>('prompt:resolved', (event) =>
      this.pending.update((prompts) => prompts.filter((prompt) => prompt.id !== event.promptId)),
    );
    void this.refresh();
  }

  async refresh(): Promise<void> {
    if (inDesktopHost()) {
      this.pending.set((await PromptsService.Pending()) ?? []);
    }
  }

  async answer(prompt: Prompt, answer: Partial<PromptAnswer>): Promise<void> {
    this.pending.update((prompts) => prompts.filter((candidate) => candidate.id !== prompt.id));
    if (inDesktopHost()) {
      await PromptsService.Answer(prompt.id, {
        choice: answer.choice ?? 'cancel',
        value: answer.value ?? '',
        remember: answer.remember ?? false,
        applyToAll: answer.applyToAll ?? false,
      });
    }
  }
}
