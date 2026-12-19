import { computed, inject, Injectable, signal } from '@angular/core';
import {
  Service as CompareService,
  type ApplyResult,
  type Comparison,
  type Row,
} from '@backend/features/compare';
import { readFailure } from '@core/runtime/failure';
import { inDesktopHost } from '@core/runtime/desktop-host';
import { SessionsStore } from '@core/sessions/sessions-store';
import { TransfersStore } from '@core/transfers/transfers-store';
import { applyLabel, compareNote, compareTotals } from './compare-summary';

/** Direction of a comparison. */
export type CompareDirection = 'upload' | 'download';
/** What counts as different. */
export type CompareCriterion = 'sizeOrDate' | 'size' | 'checksum';

/** The state of the compare dialog; provided by the dialog. */
@Injectable()
export class CompareStore {
  private readonly sessions = inject(SessionsStore);
  private readonly transfers = inject(TransfersStore);

  readonly direction = signal<CompareDirection>('upload');
  readonly criterion = signal<CompareCriterion>('sizeOrDate');
  readonly showAll = signal(false);
  readonly deleteOnlyDestination = signal(false);
  readonly comparison = signal<Comparison | undefined>(undefined);
  readonly loading = signal(false);
  readonly failure = signal('');
  readonly selected = signal<ReadonlySet<string>>(new Set());

  readonly session = computed(() => this.sessions.selected());
  readonly rows = computed<Row[]>(() => this.comparison()?.rows ?? []);
  readonly visibleRows = computed(() =>
    this.showAll() ? this.rows() : this.rows().filter((row) => row.action !== 'same'),
  );
  readonly totals = computed(() =>
    compareTotals(this.rows(), this.selected(), this.direction(), this.deleteOnlyDestination()),
  );
  readonly buttonLabel = computed(() => applyLabel(this.totals(), this.direction()));
  readonly note = computed(() =>
    compareNote(this.rows(), this.direction(), this.deleteOnlyDestination(), this.showAll()),
  );

  async compare(): Promise<void> {
    const session = this.session();
    if (!session || !inDesktopHost()) {
      return;
    }
    this.loading.set(true);
    this.failure.set('');
    try {
      const comparison = await CompareService.Compare(
        session.id,
        session.localPath,
        session.remotePath,
        {
          direction: this.direction(),
          criterion: this.criterion(),
          skipPatterns: this.transfers.preferences()?.skipPatterns ?? [],
        },
      );
      this.comparison.set(comparison);
      this.selectDefaults();
    } catch (error) {
      this.comparison.set(undefined);
      this.failure.set(readFailure(error).message);
    } finally {
      this.loading.set(false);
    }
  }

  setDirection(direction: CompareDirection): void {
    this.direction.set(direction);
    void this.compare();
  }

  setCriterion(criterion: CompareCriterion): void {
    this.criterion.set(criterion);
    void this.compare();
  }

  setDeleteOnlyDestination(on: boolean): void {
    this.deleteOnlyDestination.set(on);
    const onlyDestination = this.rows()
      .filter((row) => row.action === 'onlyDestination')
      .map((row) => row.relativePath);
    this.selected.update((selected) => {
      const next = new Set(selected);
      onlyDestination.forEach((path) => (on ? next.add(path) : next.delete(path)));
      return next;
    });
  }

  toggle(path: string): void {
    this.selected.update((selected) => {
      const next = new Set(selected);
      if (next.has(path)) {
        next.delete(path);
      } else {
        next.add(path);
      }
      return next;
    });
  }

  async apply(): Promise<ApplyResult | undefined> {
    const comparison = this.comparison();
    if (!comparison || !inDesktopHost()) {
      return undefined;
    }
    return CompareService.Apply(comparison.id, [...this.selected()], this.deleteOnlyDestination());
  }

  /** New and changed files start checked; files only on the destination when deleting is on. */
  private selectDefaults(): void {
    const selected = new Set<string>();
    for (const row of this.rows()) {
      if (
        row.action === 'new' ||
        row.action === 'changed' ||
        (row.action === 'onlyDestination' && this.deleteOnlyDestination())
      ) {
        selected.add(row.relativePath);
      }
    }
    this.selected.set(selected);
  }
}
