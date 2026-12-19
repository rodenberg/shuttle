import {
  afterRenderEffect,
  Component,
  computed,
  type ElementRef,
  inject,
  signal,
  viewChild,
} from '@angular/core';
import { PanelsStore, type PaletteTab } from '@core/workspace/panels-store';
import { Autofocus } from '@shared/autofocus';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import { filterEntries, neighbourTab, PALETTE_TABS } from './palette-entries';
import { PaletteResult } from './palette-result';
import { PaletteSources } from './palette-sources';

/**
 * Connect, jump to a bookmark, run any command or go to an open folder by
 * typing a few words; tabs narrow the list to one kind.
 */
@Component({
  selector: 'app-command-palette',
  imports: [TranslatePipe, PaletteResult, Autofocus],
  host: { '(document:keydown.escape)': 'close()' },
  template: `
    <div class="backdrop" (click)="close()"></div>
    <section class="palette" role="dialog" [attr.aria-label]="'Command palette' | t">
      <input
        class="query"
        autofocus
        autocomplete="off"
        spellcheck="false"
        role="combobox"
        aria-expanded="true"
        [placeholder]="'Search connections, bookmarks and commands' | t"
        [value]="query()"
        (input)="search($any($event.target).value)"
        (keydown.arrowdown)="move(1, $event)"
        (keydown.arrowup)="move(-1, $event)"
        (keydown.tab)="switchTab(1, $event)"
        (keydown.shift.tab)="switchTab(-1, $event)"
        (keydown.enter)="choose($event)"
      />
      <div class="tabs" role="tablist">
        @for (entry of tabs; track entry.tab) {
          <button
            type="button"
            role="tab"
            [attr.aria-selected]="tab() === entry.tab"
            (mousedown)="$event.preventDefault()"
            (click)="selectTab(entry.tab)"
          >
            {{ entry.label | t }}
            @if (counts(); as counts) {
              <span class="count" [class.none]="counts[entry.tab].length === 0">{{
                counts[entry.tab].length
              }}</span>
            }
          </button>
        }
      </div>
      <div class="results" role="listbox" #resultList>
        @for (entry of results(); track entry.identifier; let index = $index) {
          <app-palette-result
            [entry]="entry"
            [active]="index === activeIndex()"
            (chosen)="chooseAt(index, false)"
            (hovered)="activeIndex.set(index)"
          />
        } @empty {
          <p class="empty">{{ 'Nothing matches' | t }}</p>
        }
      </div>
      <footer>
        <span><kbd>↑</kbd><kbd>↓</kbd> {{ 'move' | t }}</span>
        <span><kbd>↵</kbd> {{ 'open' | t }}</span>
        <span><kbd>⌘↵</kbd> {{ 'new tab' | t }}</span>
        <span><kbd>Tab</kbd> {{ 'next tab' | t }}</span>
      </footer>
    </section>
  `,
  styleUrl: './command-palette.css',
})
export class CommandPalette {
  private readonly panels = inject(PanelsStore);
  private readonly sources = inject(PaletteSources);

  protected readonly tabs = PALETTE_TABS;
  protected readonly tab = signal<PaletteTab>(this.panels.paletteTab());
  protected readonly query = signal('');
  protected readonly activeIndex = signal(0);

  /** What each tab finds for the query, so every tab can show its count. */
  private readonly matchesByTab = computed(() => {
    const query = this.query();
    const byTab = this.sources.entries();
    return {
      connections: filterEntries(byTab.connections, query),
      bookmarks: filterEntries(byTab.bookmarks, query),
      commands: filterEntries(byTab.commands, query),
      folders: filterEntries(byTab.folders, query),
      all: filterEntries(
        [...byTab.connections, ...byTab.bookmarks, ...byTab.commands, ...byTab.folders],
        query,
      ),
    };
  });

  protected readonly results = computed(() => this.matchesByTab()[this.tab()]);
  /** Counts show once a query narrows the tabs, when they say where the matches are. */
  protected readonly counts = computed(() =>
    this.query().trim() ? this.matchesByTab() : undefined,
  );

  private readonly resultList = viewChild.required<ElementRef<HTMLElement>>('resultList');

  constructor() {
    // WebKit leaves old lines painted when the list shrinks: repaint it.
    afterRenderEffect(() => {
      this.results();
      const list = this.resultList().nativeElement;
      list.style.display = 'none';
      void list.offsetHeight;
      list.style.display = '';
    });
  }

  protected search(query: string): void {
    this.query.set(query);
    this.activeIndex.set(0);
  }

  protected selectTab(tab: PaletteTab): void {
    this.tab.set(tab);
    this.activeIndex.set(0);
  }

  protected switchTab(offset: number, event: Event): void {
    event.preventDefault();
    this.selectTab(neighbourTab(this.tab(), offset));
  }

  protected move(offset: number, event: Event): void {
    event.preventDefault();
    const count = this.results().length;
    if (count > 0) {
      this.activeIndex.set((this.activeIndex() + offset + count) % count);
    }
  }

  protected choose(event: Event): void {
    const keyboard = event as KeyboardEvent;
    this.chooseAt(this.activeIndex(), keyboard.metaKey || keyboard.ctrlKey);
  }

  /** Runs an entry; an unavailable one stays, so its reason can be read. */
  protected chooseAt(index: number, alternative: boolean): void {
    const entry = this.results()[index];
    if (!entry || entry.unavailable) {
      return;
    }
    this.close();
    (alternative && entry.runAlternative ? entry.runAlternative : entry.run)();
  }

  protected close(): void {
    this.panels.paletteOpen.set(false);
  }
}
