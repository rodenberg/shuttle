import { Injectable, signal } from '@angular/core';

/** A checkbox under the text, such as "also rename it on the remote". */
export interface PromptOption {
  label: string;
  /** What checking it implies, shown under it. */
  hint?: string;
}

/** The answer to a prompt with an option. */
export interface PromptAnswer {
  value: string;
  checked: boolean;
}

/** A one line question, such as the name of a new branch. */
export interface Prompt {
  title: string;
  label: string;
  placeholder?: string;
  initialValue?: string;
  confirmLabel: string;
  option?: PromptOption;
  resolve: (answer: PromptAnswer | undefined) => void;
}

/** Asks the user for a short text through the prompt dialog. */
@Injectable({ providedIn: 'root' })
export class PromptStore {
  readonly pending = signal<Prompt | undefined>(undefined);

  /** Resolves with the trimmed text, or undefined when the user cancels. */
  async ask(options: Omit<Prompt, 'resolve' | 'option'>): Promise<string | undefined> {
    return (await this.askWithOption(options))?.value;
  }

  /** Resolves with the trimmed text and the option, or undefined when the user cancels. */
  askWithOption(options: Omit<Prompt, 'resolve'>): Promise<PromptAnswer | undefined> {
    return new Promise((resolve) => this.pending.set({ ...options, resolve }));
  }

  answer(value: string | undefined, checked = false): void {
    const trimmed = value?.trim();
    this.pending()?.resolve(trimmed ? { value: trimmed, checked } : undefined);
    this.pending.set(undefined);
  }
}
