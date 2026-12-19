import { computed, DestroyRef, inject, Injectable, signal } from '@angular/core';
import type { Entry, Listing, ListingChangedEvent, Session } from '@backend/domain';
import type { ListRequest } from '@backend/features/sessions';
import { Service as SessionsService } from '@backend/features/sessions';
import { ToastStore } from '@core/notifications/toast-store';
import { inDesktopHost } from '@core/runtime/desktop-host';
import { readFailure, type Failure } from '@core/runtime/failure';
import { fixtureListing } from '@core/runtime/fixtures';
import { onRuntimeEvent } from '@core/runtime/runtime-events';
import { SessionPreferencesStore } from '@core/settings/session-preferences-store';
import { filterEntries, sortEntries, isFolder, type SortOrder } from './pane-sorting';
import { EMPTY_SELECTION, pruneSelection, type Selection } from './pane-selection';
import { LOCAL_SESSION, parentPath, type PaneSide } from './pane-paths';

const SORT_STORAGE_KEY = 'shuttle.pane-columns';
const DEFAULT_SORT: SortOrder = { column: 'name', descending: false };

/**
 * The state of one file pane: its folder, the pages of its listing, the
 * selection, the sort and the filter. Each pane provides its own store, so
 * two panes never share state.
 */
@Injectable()
export class PaneStore {
  private readonly preferences = inject(SessionPreferencesStore);
  private readonly toasts = inject(ToastStore);

  readonly sessionId = signal('');
  readonly side = signal<PaneSide>('remote');
  readonly session = signal<Session | undefined>(undefined);
  readonly path = signal('');
  readonly home = signal('');
  readonly entries = signal<Entry[]>([]);
  readonly nextToken = signal('');
  readonly requests = signal(0);
  readonly freeSpace = signal(-1);
  readonly loading = signal(false);
  readonly loaded = signal(false);
  readonly error = signal<Failure | undefined>(undefined);
  readonly sort = signal<SortOrder>(DEFAULT_SORT);
  readonly filter = signal('');
  readonly filterOpen = signal(false);
  readonly selection = signal<Selection>(EMPTY_SELECTION);
  readonly renaming = signal<string | undefined>(undefined);
  /** Bumped to ask the header to focus the filter field. */
  readonly filterFocus = signal(0);
  /** Bumped to ask the table to focus itself. */
  readonly focusRequest = signal(0);

  readonly showHidden = computed(() => this.preferences.values().showHidden);
  readonly visible = computed(() =>
    sortEntries(
      filterEntries(this.entries(), this.showHidden(), this.filter()),
      this.sort(),
      this.preferences.values().foldersFirst,
    ),
  );
  readonly selectedEntries = computed(() => {
    const paths = this.selection().paths;
    return this.visible().filter((entry) => paths.has(entry.path));
  });
  readonly isRemote = computed(() => this.side() === 'remote');
  readonly kind = computed(() =>
    this.isRemote() ? (this.session()?.protocol ?? 'sftp') : 'local',
  );
  readonly atRoot = computed(() => parentPath(this.path()) === this.path());

  private generation = 0;

  /**
   * Reads one page of a folder: the backend in the desktop window, the
   * fixtures outside it. Tests replace it.
   */
  listPage: (request: ListRequest) => Promise<Listing> = (request) =>
    inDesktopHost()
      ? SessionsService.List(request)
      : Promise.resolve({
          path: request.path,
          entries: fixtureListing(request.path, this.isRemote()),
          nextToken: '',
          freeSpace: this.isRemote() ? 38e9 : 212e9,
        });

  constructor() {
    const unsubscribe = onRuntimeEvent<ListingChangedEvent>('listing:changed', (event) =>
      this.listingChanged(event),
    );
    inject(DestroyRef).onDestroy(unsubscribe);
  }

  /** Reloads quietly when the app changed the folder on screen. */
  listingChanged(event: ListingChangedEvent): void {
    if (event.sessionId === this.backendSessionId() && samePath(event.path, this.path())) {
      void this.load(this.path(), { fresh: true, quiet: true });
    }
  }

  /** The session the backend knows the pane by: "local" for the local disk. */
  backendSessionId(): string {
    return this.side() === 'local' ? LOCAL_SESSION : this.sessionId();
  }

  configure(session: Session, side: PaneSide): void {
    this.sessionId.set(session.id);
    this.side.set(side);
    this.session.set(session);
    this.sort.set(readSort(this.kind()));
  }

  /** Lists a folder; the previous listing stays on screen while it loads. */
  async load(path: string, options: { fresh?: boolean; quiet?: boolean } = {}): Promise<void> {
    const generation = ++this.generation;
    const changedFolder = path !== this.path();
    this.loading.set(true);
    try {
      const listing = await this.listPage({
        sessionId: this.backendSessionId(),
        path,
        token: '',
        fresh: options.fresh ?? false,
      });
      if (generation !== this.generation) {
        return;
      }
      this.path.set(path);
      this.entries.set(listing.entries ?? []);
      this.nextToken.set(listing.nextToken);
      this.freeSpace.set(listing.freeSpace);
      this.requests.set(1);
      this.error.set(undefined);
      this.loaded.set(true);
      this.selection.set(
        changedFolder ? EMPTY_SELECTION : pruneSelection(this.selection(), this.entries()),
      );
      if (changedFolder) {
        this.filter.set('');
      }
    } catch (error) {
      if (generation !== this.generation) {
        return;
      }
      const failure = readFailure(error);
      if (!this.isRemote() && failure.kind === 'notFound' && inDesktopHost()) {
        const existing = await SessionsService.LocalExists(path);
        if (existing !== path) {
          this.toasts.show(`${path} is gone. Showing ${existing}.`, 'warning');
          await this.load(existing);
          return;
        }
      }
      if (options.quiet && this.loaded()) {
        return;
      }
      if (changedFolder && this.loaded()) {
        this.toasts.show(failure.message, 'error');
      } else {
        this.error.set(failure);
      }
    } finally {
      if (generation === this.generation) {
        this.loading.set(false);
      }
    }
  }

  /** Loads the next page of a paged listing (S3). */
  async loadMore(): Promise<void> {
    const token = this.nextToken();
    if (!token || this.loading()) {
      return;
    }
    const generation = this.generation;
    this.loading.set(true);
    try {
      const listing = await this.listPage({
        sessionId: this.backendSessionId(),
        path: this.path(),
        token,
        fresh: false,
      });
      if (generation === this.generation) {
        this.entries.update((entries) => [...entries, ...(listing.entries ?? [])]);
        this.nextToken.set(listing.nextToken);
        this.requests.update((count) => count + 1);
      }
    } catch (error) {
      this.toasts.showFailure(error);
    } finally {
      this.loading.set(false);
    }
  }

  refresh(): Promise<void> {
    return this.load(this.path(), { fresh: true });
  }

  goUp(): Promise<void> {
    return this.load(parentPath(this.path()));
  }

  enter(entry: Entry): Promise<void> {
    return this.load(entry.path);
  }

  setSort(sort: SortOrder): void {
    this.sort.set(sort);
    writeSort(this.kind(), sort);
  }

  setSelection(selection: Selection): void {
    this.selection.set(selection);
  }

  selectOnly(path: string): void {
    this.selection.set({ paths: new Set([path]), anchor: path, cursor: path });
  }

  /** The selected entries, or the entry under the cursor. */
  targets(): Entry[] {
    const selected = this.selectedEntries();
    if (selected.length > 0) {
      return selected;
    }
    const cursor = this.visible().find((entry) => entry.path === this.selection().cursor);
    return cursor ? [cursor] : [];
  }

  /** Shows the filter field and gives it the keyboard. */
  openFilter(): void {
    this.filterOpen.set(true);
    this.filterFocus.update((count) => count + 1);
  }

  /** True when the pane lists the buckets of an S3 connection. */
  listsBuckets(): boolean {
    return this.isRemote() && !!this.session()?.capabilities.buckets && this.path() === '/';
  }
}

/** True for what a transfer moves as a folder. */
export function movesAsFolder(entry: Entry): boolean {
  return isFolder(entry);
}

function samePath(first: string, second: string): boolean {
  const trim = (value: string) => (value.length > 1 ? value.replace(/[\\/]+$/, '') : value);
  return trim(first) === trim(second);
}

function readSort(kind: string): SortOrder {
  try {
    const stored = JSON.parse(localStorage.getItem(SORT_STORAGE_KEY) ?? '{}') as Record<
      string,
      SortOrder
    >;
    return stored[kind] ?? DEFAULT_SORT;
  } catch {
    return DEFAULT_SORT;
  }
}

function writeSort(kind: string, sort: SortOrder): void {
  try {
    const stored = JSON.parse(localStorage.getItem(SORT_STORAGE_KEY) ?? '{}') as Record<
      string,
      SortOrder
    >;
    stored[kind] = sort;
    localStorage.setItem(SORT_STORAGE_KEY, JSON.stringify(stored));
  } catch {
    // The sort applies to this session only.
  }
}
