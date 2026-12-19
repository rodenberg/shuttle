import { Component, computed, effect, inject, input, signal } from '@angular/core';
import type { Prompt } from '@backend/domain';
import { PromptsStore } from '@core/prompts/prompts-store';
import { SessionPreferencesStore } from '@core/settings/session-preferences-store';
import { PanelsStore } from '@core/workspace/panels-store';
import { DialogFrame } from '@shared/dialog-frame';
import { Icon } from '@shared/icon';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import {
  conflictChoices,
  conflictSides,
  conflictTitle,
  newerChips,
  sizeAndDate,
} from './prompt-text';

/** A file that already exists at the destination: both sides, and what to do. */
@Component({
  selector: 'app-conflict-prompt',
  imports: [DialogFrame, Icon, TranslatePipe],
  templateUrl: './conflict-prompt.html',
  styleUrl: './conflict-prompt.css',
})
export class ConflictPrompt {
  readonly prompt = input.required<Prompt>();
  private readonly prompts = inject(PromptsStore);
  private readonly preferences = inject(SessionPreferencesStore);
  private readonly panels = inject(PanelsStore);

  protected readonly details = computed(() => this.prompt().details ?? {});
  protected readonly title = computed(() =>
    conflictTitle(
      this.details()['name'] ?? '',
      this.details()['connectionName'] ?? '',
      this.details()['direction'] ?? '',
    ),
  );
  protected readonly sides = computed(() => conflictSides(this.details()['direction'] ?? ''));
  protected readonly chips = computed(() =>
    newerChips(
      this.details()['newer'] ?? 'same',
      this.details()['sourceModified'] ?? '',
      this.details()['destinationModified'] ?? '',
    ),
  );
  protected readonly source = computed(() =>
    sizeAndDate(
      this.details()['sourceSize'] ?? '0',
      this.details()['sourceModified'] ?? '',
      this.preferences.sizeUnits(),
    ),
  );
  protected readonly destination = computed(() =>
    sizeAndDate(
      this.details()['destinationSize'] ?? '0',
      this.details()['destinationModified'] ?? '',
      this.preferences.sizeUnits(),
    ),
  );
  protected readonly choices = computed(() =>
    conflictChoices(
      this.prompt().choices ?? [],
      this.details()['name'] ?? '',
      this.details()['direction'] ?? '',
    ),
  );
  protected readonly chosen = signal('');
  protected readonly applyToAll = signal(true);

  constructor() {
    effect(() => {
      const choices = this.choices();
      this.prompt();
      this.chosen.set(choices[0]?.value ?? 'overwrite');
    });
  }

  protected continue(): void {
    void this.prompts.answer(this.prompt(), {
      choice: this.chosen(),
      applyToAll: this.prompt().remaining > 0 && this.applyToAll(),
    });
  }

  protected cancelBatch(): void {
    void this.prompts.answer(this.prompt(), { choice: 'cancel' });
  }

  protected openSettings(): void {
    this.panels.openSettings('transfers');
  }
}
