import { computed, effect, inject, Injectable, signal, untracked } from '@angular/core';
import type { ObjectDetails } from '@backend/domain';
import { Service as SessionsService } from '@backend/features/sessions';
import { inDesktopHost } from '@core/runtime/desktop-host';
import { readFailure } from '@core/runtime/failure';
import { ActivePaneStore } from '@core/workspace/active-pane-store';
import { PanelsStore } from '@core/workspace/panels-store';
import { isFolder } from '@features/file-pane/pane-sorting';

/** Tabs of the inspector. */
export type InspectorTab = 'info' | 'metadata';

/** The details of the selection of the pane with the keyboard. */
@Injectable({ providedIn: 'root' })
export class InspectorStore {
  private readonly panes = inject(ActivePaneStore);
  private readonly panels = inject(PanelsStore);

  readonly tab = signal<InspectorTab>('info');
  readonly details = signal<ObjectDetails | undefined>(undefined);
  readonly loading = signal(false);
  readonly failure = signal('');

  /** The pane the inspector follows: the active one, else the remote pane. */
  readonly pane = computed(() => this.panes.active() ?? this.panes.selectedRemote());
  readonly entries = computed(() => this.pane()?.selectedEntries() ?? []);
  readonly entry = computed(() => (this.entries().length === 1 ? this.entries()[0] : undefined));
  readonly session = computed(() => this.pane()?.session());
  /** True for one S3 object, which has details, metadata and share links. */
  readonly isObject = computed(() => {
    const entry = this.entry();
    return (
      !!entry && !!this.pane()?.isRemote() && this.session()?.protocol === 's3' && !isFolder(entry)
    );
  });

  private generation = 0;

  constructor() {
    effect(() => {
      const open = this.panels.inspectorOpen();
      const entry = this.entry();
      const isObject = this.isObject();
      const sessionId = this.session()?.id;
      untracked(() => {
        if (!isObject && this.tab() === 'metadata') {
          this.tab.set('info');
        }
        if (open && isObject && entry && sessionId) {
          void this.load(sessionId, entry.path);
        } else {
          this.details.set(undefined);
        }
      });
    });
  }

  /** Reads the details of the object again, after a change. */
  reload(): void {
    const entry = this.entry();
    const sessionId = this.session()?.id;
    if (entry && sessionId && this.isObject()) {
      void this.load(sessionId, entry.path);
    }
  }

  private async load(sessionId: string, path: string): Promise<void> {
    const generation = ++this.generation;
    this.failure.set('');
    if (!inDesktopHost()) {
      return;
    }
    this.loading.set(true);
    try {
      const details = await SessionsService.ObjectDetails(sessionId, path);
      if (generation === this.generation) {
        this.details.set(details);
      }
    } catch (error) {
      if (generation === this.generation) {
        this.details.set(undefined);
        this.failure.set(readFailure(error).message);
      }
    } finally {
      if (generation === this.generation) {
        this.loading.set(false);
      }
    }
  }
}
