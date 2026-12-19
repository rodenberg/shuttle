import { Injectable, signal } from '@angular/core';
import type { Bookmark } from '@backend/domain';
import { Service as BookmarksService } from '@backend/features/bookmarks';
import { inDesktopHost } from '@core/runtime/desktop-host';
import { FIXTURE_BOOKMARKS } from '@core/runtime/fixtures';
import { onRuntimeEvent } from '@core/runtime/runtime-events';
import { UNSET_TIME } from '@shared/format';

/** Holds the bookmarks of every connection. */
@Injectable({ providedIn: 'root' })
export class BookmarksStore {
  readonly bookmarks = signal<Bookmark[]>([]);

  constructor() {
    void this.refresh();
    onRuntimeEvent('bookmarks:changed', () => void this.refresh());
  }

  async refresh(): Promise<void> {
    if (!inDesktopHost()) {
      this.bookmarks.set(FIXTURE_BOOKMARKS);
      return;
    }
    this.bookmarks.set((await BookmarksService.Bookmarks()) ?? []);
  }

  isBookmarked(connectionId: string, path: string): boolean {
    return this.bookmarks().some(
      (bookmark) => bookmark.connectionId === connectionId && bookmark.path === path,
    );
  }

  async add(connectionId: string, path: string, name: string): Promise<void> {
    if (inDesktopHost()) {
      await BookmarksService.Save({
        id: '',
        connectionId,
        name,
        path,
        position: 0,
        createdAt: UNSET_TIME,
      });
    }
  }

  async remove(identifier: string): Promise<void> {
    if (inDesktopHost()) {
      await BookmarksService.Delete(identifier);
    }
  }

  async toggle(connectionId: string, path: string, name: string): Promise<void> {
    const existing = this.bookmarks().find(
      (bookmark) => bookmark.connectionId === connectionId && bookmark.path === path,
    );
    if (existing) {
      await this.remove(existing.id);
    } else {
      await this.add(connectionId, path, name);
    }
  }
}
