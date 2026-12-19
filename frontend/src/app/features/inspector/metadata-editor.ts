import { Component, effect, inject, signal, untracked } from '@angular/core';
import { Service as SessionsService } from '@backend/features/sessions';
import { ToastStore } from '@core/notifications/toast-store';
import { inDesktopHost } from '@core/runtime/desktop-host';
import { IconButton } from '@shared/icon-button';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import { InspectorStore } from './inspector-store';

interface Pair {
  key: string;
  value: string;
}

/** The modification time Shuttle keeps on uploads; shown, not edited here. */
const MODIFIED_TIME_KEY = 'mtime';

/** Content type, cache control and x-amz-meta pairs of an object; Save copies it onto itself. */
@Component({
  selector: 'app-metadata-editor',
  imports: [IconButton, TranslatePipe],
  template: `
    <label class="field">
      <span class="field-label">{{ 'Content type' | t }}</span>
      <input
        class="text-input"
        [value]="contentType()"
        (input)="contentType.set($any($event.target).value)"
      />
    </label>
    <label class="field">
      <span class="field-label">{{ 'Cache control' | t }}</span>
      <input
        class="text-input"
        [value]="cacheControl()"
        placeholder="max-age=3600"
        (input)="cacheControl.set($any($event.target).value)"
      />
    </label>
    <h4>{{ 'Custom metadata' | t }} <span class="prefix">x-amz-meta-</span></h4>
    @for (pair of pairs(); track $index) {
      <div class="pair">
        <input
          class="text-input"
          [value]="pair.key"
          [placeholder]="'key' | t"
          (input)="update($index, 'key', $any($event.target).value)"
        />
        <input
          class="text-input"
          [value]="pair.value"
          [placeholder]="'value' | t"
          (input)="update($index, 'value', $any($event.target).value)"
        />
        <app-icon-button icon="minus" label="Remove" (pressed)="remove($index)" />
      </div>
    }
    <div class="actions">
      <button type="button" class="button small" (click)="add()">{{ 'Add a pair' | t }}</button>
      <button type="button" class="button small primary" [disabled]="saving()" (click)="save()">
        {{ 'Save' | t }}
      </button>
    </div>
    <p class="note">{{ 'Saving copies the object onto itself with the new metadata.' | t }}</p>
  `,
  styleUrl: './inspector.css',
  styles: `
    :host {
      border-top: 0;
    }
    .field {
      display: grid;
      gap: var(--space-2);
      margin-bottom: var(--space-5);
    }
    .prefix {
      font-family: var(--font-mono);
      text-transform: none;
    }
    .pair {
      display: grid;
      grid-template-columns: 1fr 1fr auto;
      gap: var(--space-3);
      margin-bottom: var(--space-3);
    }
  `,
})
export class MetadataEditor {
  private readonly inspector = inject(InspectorStore);
  private readonly toasts = inject(ToastStore);
  protected readonly contentType = signal('');
  protected readonly cacheControl = signal('');
  protected readonly pairs = signal<Pair[]>([]);
  protected readonly saving = signal(false);

  constructor() {
    effect(() => {
      const details = this.inspector.details();
      untracked(() => {
        this.contentType.set(details?.contentType ?? '');
        this.cacheControl.set(details?.cacheControl ?? '');
        const metadata = details?.metadata ?? {};
        this.pairs.set(
          Object.entries(metadata)
            .filter(([key]) => key !== MODIFIED_TIME_KEY)
            .map(([key, value]) => ({ key, value: value ?? '' })),
        );
      });
    });
  }

  protected add(): void {
    this.pairs.update((pairs) => [...pairs, { key: '', value: '' }]);
  }

  protected remove(index: number): void {
    this.pairs.update((pairs) => pairs.filter((_, position) => position !== index));
  }

  protected update(index: number, field: keyof Pair, value: string): void {
    this.pairs.update((pairs) =>
      pairs.map((pair, position) => (position === index ? { ...pair, [field]: value } : pair)),
    );
  }

  protected async save(): Promise<void> {
    const entry = this.inspector.entry();
    const sessionId = this.inspector.session()?.id;
    if (!entry || !sessionId || !inDesktopHost()) {
      return;
    }
    const metadata: Record<string, string> = {};
    const kept = this.inspector.details()?.metadata?.[MODIFIED_TIME_KEY];
    if (kept) {
      metadata[MODIFIED_TIME_KEY] = kept;
    }
    for (const pair of this.pairs()) {
      if (pair.key.trim()) {
        metadata[pair.key.trim().toLowerCase()] = pair.value;
      }
    }
    this.saving.set(true);
    try {
      await SessionsService.SetMetadata(sessionId, entry.path, {
        contentType: this.contentType(),
        cacheControl: this.cacheControl(),
        metadata,
      });
      this.toasts.show('Metadata saved', 'success');
      this.inspector.reload();
    } catch (error) {
      this.toasts.showFailure(error);
    } finally {
      this.saving.set(false);
    }
  }
}
