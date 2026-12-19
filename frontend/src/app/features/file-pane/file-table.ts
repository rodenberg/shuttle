import {
  Component,
  computed,
  DestroyRef,
  effect,
  ElementRef,
  inject,
  input,
  output,
  signal,
  viewChild,
  afterNextRender,
} from '@angular/core';
import type { Entry } from '@backend/domain';
import { TransfersStore } from '@core/transfers/transfers-store';
import { SessionPreferencesStore } from '@core/settings/session-preferences-store';
import { PanelsStore } from '@core/workspace/panels-store';
import { Icon } from '@shared/icon';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import { FileRow, type ExtraColumn } from './file-row';
import { nextSort, isFolder, type SortColumn } from './pane-sorting';
import type { PaneStore } from './pane-store';
import { ColumnWidthsStore } from './column-widths-store';
import { columnTemplate, MINIMUM_NAME_WIDTH, resetDivider, resizeColumns } from './column-widths';

const COMFORTABLE_ROW_HEIGHT = 30;
const COMPACT_ROW_HEIGHT = 26;
/** Rows rendered above and below the visible ones. */
const OVERSCAN_ROWS = 8;
/** How close to the end, in rows, the next page of a paged listing loads. */
const LOAD_MORE_DISTANCE_ROWS = 20;
/** How far an arrow key moves a focused column divider, in pixels. */
const KEY_STEP = 8;
const KEY_STEP_LARGE = 32;

/** A row event with the entry it happened on. */
export interface RowEvent {
  entry: Entry;
  event: MouseEvent;
}

/**
 * The column header and a virtual list of rows: only the rows on screen are
 * in the page, so 100,000 entries scroll smoothly.
 */
@Component({
  selector: 'app-file-table',
  imports: [FileRow, Icon, TranslatePipe],
  host: {
    '[style.--file-row-height.px]': 'rowHeight()',
    '[style.--file-columns]': 'columns()',
  },
  template: `
    <div class="header" role="row" #header>
      @for (column of headerColumns(); track column.id; let index = $index, last = $last) {
        <div class="cell">
          <button
            type="button"
            class="column"
            [class.end]="column.id === 'size'"
            (click)="sortBy(column.id)"
          >
            <span class="label">{{ column.label | t }}</span>
            @if (pane().sort().column === column.id) {
              <app-icon [name]="pane().sort().descending ? 'chevronDown' : 'up'" [size]="10" />
            }
          </button>
          @if (!last) {
            <span
              class="divider"
              role="separator"
              tabindex="0"
              aria-orientation="vertical"
              [attr.aria-label]="'Resize the columns' | t"
              [attr.title]="'Drag to resize, double click to reset' | t"
              [class.dragging]="resizing() === index"
              (pointerdown)="startResize($event, index)"
              (dblclick)="resetDivider(index)"
              (keydown)="resizeWithKeys($event, index)"
            ></span>
          }
        </div>
      }
    </div>
    <div
      #viewport
      class="viewport"
      tabindex="-1"
      (scroll)="scrolled()"
      (contextmenu)="background.emit($event)"
    >
      <div class="spacer" [style.height.px]="totalHeight()">
        <div class="window" [style.transform]="'translateY(' + offset() + 'px)'">
          @for (entry of rows(); track entry.path) {
            <app-file-row
              [entry]="entry"
              [selected]="pane().selection().paths.has(entry.path)"
              [cursor]="pane().selection().cursor === entry.path"
              [renaming]="pane().renaming() === entry.path"
              [extra]="extra()"
              [units]="units()"
              [progress]="progressOf(entry)"
              [attr.draggable]="pane().renaming() !== entry.path"
              [attr.data-file-drop-target]="dropAttribute(entry)"
              [attr.data-drop-session]="
                dropAttribute(entry) === null ? null : pane().backendSessionId()
              "
              [attr.data-drop-target]="dropAttribute(entry) === null ? null : pane().side()"
              [attr.data-drop-folder]="dropAttribute(entry) === null ? null : entry.path"
              (click)="rowClick.emit({ entry, event: $event })"
              (dblclick)="rowOpen.emit({ entry, event: $event })"
              (contextmenu)="rowMenu.emit({ entry, event: $event }); $event.stopPropagation()"
              (dragstart)="rowDrag.emit({ entry, event: $event })"
              (dragover)="rowDragOver.emit({ entry, event: $event })"
              (dragleave)="rowDragLeave($event)"
              (drop)="rowDrop.emit({ entry, event: $event })"
              (renamed)="renamed.emit({ entry, name: $event })"
            />
          }
        </div>
      </div>
      <ng-content />
    </div>
  `,
  styleUrl: './file-table.css',
})
export class FileTable {
  readonly pane = input.required<PaneStore>();
  readonly rowClick = output<RowEvent>();
  readonly rowOpen = output<RowEvent>();
  readonly rowMenu = output<RowEvent>();
  readonly rowDrag = output<{ entry: Entry; event: DragEvent }>();
  readonly rowDragOver = output<{ entry: Entry; event: DragEvent }>();
  readonly rowDrop = output<{ entry: Entry; event: DragEvent }>();
  readonly background = output<MouseEvent>();
  readonly renamed = output<{ entry: Entry; name: string }>();

  private readonly transfers = inject(TransfersStore);
  private readonly preferences = inject(SessionPreferencesStore);
  private readonly panels = inject(PanelsStore);
  private readonly columnWidths = inject(ColumnWidthsStore);
  private readonly header = viewChild.required<ElementRef<HTMLElement>>('header');
  private readonly viewport = viewChild.required<ElementRef<HTMLElement>>('viewport');
  private readonly scrollTop = signal(0);
  private readonly viewportHeight = signal(0);

  protected readonly units = computed(() => this.preferences.sizeUnits());
  protected readonly rowHeight = computed(() =>
    this.panels.density() === 'compact' ? COMPACT_ROW_HEIGHT : COMFORTABLE_ROW_HEIGHT,
  );
  protected readonly extra = computed<ExtraColumn>(() => {
    const pane = this.pane();
    if (!pane.isRemote()) {
      return 'none';
    }
    return pane.session()?.protocol === 's3' ? 'storageClass' : 'permissions';
  });
  protected readonly columns = computed(() =>
    columnTemplate(
      this.columnWidths.widths(),
      this.headerColumns().map((column) => column.id),
    ),
  );
  /** The divider being dragged, by the index of the column on its left. */
  protected readonly resizing = signal<number | undefined>(undefined);
  protected readonly headerColumns = computed(() => {
    const columns: { id: SortColumn; label: string }[] = [
      { id: 'name', label: 'Name' },
      { id: 'size', label: 'Size' },
      { id: 'modified', label: 'Modified' },
    ];
    if (this.extra() === 'permissions') {
      columns.push({ id: 'permissions', label: 'Permissions' });
    } else if (this.extra() === 'storageClass') {
      columns.push({ id: 'storageClass', label: 'Storage class' });
    }
    return columns;
  });
  protected readonly totalHeight = computed(() => this.pane().visible().length * this.rowHeight());
  private readonly firstIndex = computed(() =>
    Math.max(0, Math.floor(this.scrollTop() / this.rowHeight()) - OVERSCAN_ROWS),
  );
  protected readonly offset = computed(() => this.firstIndex() * this.rowHeight());
  protected readonly rows = computed(() => {
    const count = Math.ceil(this.viewportHeight() / this.rowHeight()) + OVERSCAN_ROWS * 2;
    return this.pane()
      .visible()
      .slice(this.firstIndex(), this.firstIndex() + count);
  });

  constructor() {
    afterNextRender(() => {
      const element = this.viewport().nativeElement;
      const observer = new ResizeObserver(() => this.viewportHeight.set(element.clientHeight));
      observer.observe(element);
      this.viewportHeight.set(element.clientHeight);
      this.destroyRef.onDestroy(() => observer.disconnect());
    });
    // Keeps the cursor row on screen as the keyboard moves it.
    effect(() => {
      const cursor = this.pane().selection().cursor;
      const index = this.pane()
        .visible()
        .findIndex((entry) => entry.path === cursor);
      if (index >= 0) {
        this.reveal(index);
      }
    });
    effect(() => {
      this.pane().focusRequest();
      this.viewport()?.nativeElement.focus({ preventScroll: true });
    });
  }

  private readonly destroyRef = inject(DestroyRef);

  protected scrolled(): void {
    const element = this.viewport().nativeElement;
    this.scrollTop.set(element.scrollTop);
    const remaining =
      (element.scrollHeight - element.scrollTop - element.clientHeight) / this.rowHeight();
    if (remaining < LOAD_MORE_DISTANCE_ROWS && this.pane().nextToken()) {
      void this.pane().loadMore();
    }
  }

  /** Drags a divider; the columns follow the pointer until it is released. */
  protected startResize(event: PointerEvent, divider: number): void {
    if (event.button !== 0) {
      return;
    }
    event.preventDefault();
    const handle = event.currentTarget as HTMLElement;
    handle.setPointerCapture(event.pointerId);
    const start = this.columnWidths.widths();
    const order = this.headerColumns().map((column) => column.id);
    const startX = event.clientX;
    const nameRoom = this.nameWidth() - MINIMUM_NAME_WIDTH;
    this.resizing.set(divider);
    const move = (moved: PointerEvent) =>
      this.columnWidths.preview(
        resizeColumns(start, order, divider, moved.clientX - startX, nameRoom),
      );
    const end = () => {
      handle.removeEventListener('pointermove', move);
      handle.removeEventListener('pointerup', end);
      handle.removeEventListener('pointercancel', end);
      this.resizing.set(undefined);
      this.columnWidths.commit(this.columnWidths.widths());
    };
    handle.addEventListener('pointermove', move);
    handle.addEventListener('pointerup', end);
    handle.addEventListener('pointercancel', end);
  }

  protected resetDivider(divider: number): void {
    const order = this.headerColumns().map((column) => column.id);
    this.columnWidths.commit(resetDivider(this.columnWidths.widths(), order, divider));
  }

  /** Left and right move a focused divider; Shift moves it further. */
  protected resizeWithKeys(event: KeyboardEvent, divider: number): void {
    const step = event.shiftKey ? KEY_STEP_LARGE : KEY_STEP;
    const delta = event.key === 'ArrowLeft' ? -step : event.key === 'ArrowRight' ? step : 0;
    if (delta === 0) {
      return;
    }
    event.preventDefault();
    event.stopPropagation();
    const order = this.headerColumns().map((column) => column.id);
    this.columnWidths.commit(
      resizeColumns(
        this.columnWidths.widths(),
        order,
        divider,
        delta,
        this.nameWidth() - MINIMUM_NAME_WIDTH,
      ),
    );
  }

  private nameWidth(): number {
    const first = this.header().nativeElement.firstElementChild as HTMLElement | null;
    return first?.getBoundingClientRect().width ?? MINIMUM_NAME_WIDTH;
  }

  protected sortBy(column: SortColumn): void {
    this.pane().setSort(nextSort(this.pane().sort(), column));
  }

  protected progressOf(entry: Entry): number | undefined {
    const transfer = this.transfers.inFlightByPath().get(entry.path);
    if (!transfer || transfer.sizeBytes <= 0) {
      return undefined;
    }
    return this.transfers.progressOf(transfer).transferredBytes / transfer.sizeBytes;
  }

  /** Folder rows of the remote pane take files dropped from Finder. */
  protected dropAttribute(entry: Entry): string | null {
    return isFolder(entry) && this.pane().isRemote() ? '' : null;
  }

  protected rowDragLeave(event: DragEvent): void {
    (event.currentTarget as HTMLElement).classList.remove('drop-target');
  }

  private reveal(index: number): void {
    const element = this.viewport()?.nativeElement;
    if (!element) {
      return;
    }
    const top = index * this.rowHeight();
    if (top < element.scrollTop) {
      element.scrollTop = top;
    } else if (top + this.rowHeight() > element.scrollTop + element.clientHeight) {
      element.scrollTop = top + this.rowHeight() - element.clientHeight;
    }
  }
}
