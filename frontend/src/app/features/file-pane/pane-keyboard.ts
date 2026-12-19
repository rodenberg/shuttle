import { inject, Injectable } from '@angular/core';
import { onMacOS } from '@core/runtime/desktop-host';
import { PaneActions } from './pane-actions';
import { moveSelection, selectAll, typeAheadMatch, EMPTY_SELECTION } from './pane-selection';
import { PaneStore } from './pane-store';

/** Typing pauses longer than this start a new type-ahead search. */
const TYPE_AHEAD_RESET_MILLISECONDS = 800;
/** Rows a Page Up or Page Down moves. */
const PAGE_ROWS = 15;

/**
 * The keys of a focused pane: arrows move, Shift extends, Enter opens, the
 * letters jump to the first matching name. The commands of the window
 * (rename, delete, transfers) are in pane-commands.
 */
@Injectable()
export class PaneKeyboard {
  private readonly store = inject(PaneStore);
  private readonly actions = inject(PaneActions);
  private typed = '';
  private typedAt = 0;

  handle(event: KeyboardEvent): void {
    const target = event.target as HTMLElement;
    if (target.closest('input, textarea, [contenteditable]')) {
      return;
    }
    const entries = this.store.visible();
    const mod = onMacOS() ? event.metaKey : event.ctrlKey;
    switch (event.key) {
      case 'ArrowDown':
      case 'ArrowUp':
        if (mod) {
          return;
        }
        this.store.setSelection(
          moveSelection(
            this.store.selection(),
            entries,
            event.key === 'ArrowDown' ? 1 : -1,
            event.shiftKey,
          ),
        );
        break;
      case 'PageDown':
      case 'PageUp':
        this.store.setSelection(
          moveSelection(
            this.store.selection(),
            entries,
            event.key === 'PageDown' ? PAGE_ROWS : -PAGE_ROWS,
            event.shiftKey,
          ),
        );
        break;
      case 'Home':
      case 'End':
        this.store.setSelection(
          moveSelection(
            this.store.selection(),
            entries,
            event.key === 'Home' ? -entries.length : entries.length,
            event.shiftKey,
          ),
        );
        break;
      case 'Enter':
        this.openCursor();
        break;
      case 'Escape':
        if (this.store.filter()) {
          this.store.filter.set('');
          this.store.filterOpen.set(false);
        } else {
          this.store.setSelection(EMPTY_SELECTION);
        }
        break;
      case 'Backspace':
        if (mod) {
          return;
        }
        void this.store.goUp();
        break;
      default:
        if (mod && event.key.toLowerCase() === 'a') {
          this.store.setSelection(selectAll(entries));
          break;
        }
        if (event.key.length !== 1 || mod || event.altKey) {
          return;
        }
        this.typeAhead(event.key);
    }
    event.preventDefault();
  }

  private openCursor(): void {
    const cursor = this.store.selection().cursor;
    const entry =
      this.store.visible().find((candidate) => candidate.path === cursor) ??
      this.store.selectedEntries()[0];
    if (entry) {
      void this.actions.open(this.store, entry);
    }
  }

  private typeAhead(character: string): void {
    const now = Date.now();
    this.typed =
      now - this.typedAt > TYPE_AHEAD_RESET_MILLISECONDS ? character : this.typed + character;
    this.typedAt = now;
    const match = typeAheadMatch(this.store.visible(), this.typed, this.store.selection().cursor);
    if (match) {
      this.store.selectOnly(match.path);
    }
  }
}
