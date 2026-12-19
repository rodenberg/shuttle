import { Component, computed, effect, ElementRef, inject, input, viewChild } from '@angular/core';
import { BookmarksStore } from '@core/connections/bookmarks-store';
import { ContextMenuStore } from '@core/dialogs/context-menu-store';
import { SessionPreferencesStore } from '@core/settings/session-preferences-store';
import { Icon, type IconName } from '@shared/icon';
import { IconButton } from '@shared/icon-button';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import { Breadcrumbs } from './breadcrumbs';
import { bucketAndKey } from './pane-addresses';
import { PaneActions } from './pane-actions';
import { PaneFileActions } from './pane-file-actions';
import { baseName, resolveTypedPath } from './pane-paths';
import type { PaneStore } from './pane-store';
import { UnfinishedUploadsCleaner } from './unfinished-uploads';

/** The top of a pane: where it is, its path and its buttons. */
@Component({
  selector: 'app-pane-header',
  imports: [Icon, IconButton, TranslatePipe, Breadcrumbs],
  template: `
    <app-icon class="kind" [name]="kindIcon()" [size]="16" />
    <span class="label">{{ (pane().isRemote() ? 'Remote' : 'Local') | t }}</span>
    @if (s3()) {
      <button
        type="button"
        class="bucket"
        [class.named]="!!bucket()"
        [attr.title]="bucket() || ('All buckets' | t)"
        (click)="bucketMenu($event)"
      >
        <span class="bucket-text">{{ bucket() || ('All buckets' | t) }}</span>
        <app-icon class="bucket-arrow" name="chevronDown" [size]="12" />
      </button>
    }
    <app-breadcrumbs
      [path]="pane().path()"
      [home]="pane().home()"
      (navigate)="pane().load($event)"
      (typed)="goTo($event)"
    />
    @if ((s3() && !pane().listsBuckets()) || pane().filterOpen()) {
      <label class="prefix">
        <app-icon name="filter" [size]="13" />
        <input
          #filterField
          (keydown.escape)="closeFilter()"
          [placeholder]="(s3() ? 'Filter by prefix' : 'Filter by name') | t"
          [value]="pane().filter()"
          (input)="pane().filter.set($any($event.target).value)"
        />
      </label>
    }
    <div class="tools">
      @if (pane().isRemote()) {
        <app-icon-button
          icon="star"
          [label]="bookmarkLabel()"
          [filled]="bookmarked()"
          [disabled]="!pane().session()?.connectionId"
          (pressed)="toggleBookmark()"
        />
      }
      <app-icon-button
        icon="up"
        label="Go up"
        [disabled]="pane().atRoot()"
        (pressed)="pane().goUp()"
      />
      <app-icon-button icon="refresh" label="Refresh" (pressed)="pane().refresh()" />
      <app-icon-button
        icon="folderPlus"
        label="New folder"
        [disabled]="pane().listsBuckets()"
        (pressed)="files.newFolder(pane())"
      />
      <app-icon-button
        [icon]="pane().showHidden() ? 'show' : 'hide'"
        label="Show hidden files"
        [active]="pane().showHidden()"
        (pressed)="toggleHidden()"
      />
      @if (uploadButton()) {
        <app-icon-button
          icon="upload"
          label="Upload…"
          (pressed)="actions.chooseAndUpload(pane())"
        />
      }
    </div>
  `,
  styles: `
    :host {
      display: flex;
      align-items: center;
      gap: var(--space-4);
      height: 44px;
      padding: 0 var(--space-4) 0 var(--space-6);
      border-bottom: 1px solid var(--color-border);
    }
    .kind {
      color: var(--color-text-muted);
    }
    .label {
      color: var(--color-text-strong);
      font-size: var(--text-sm);
      font-weight: 700;
      letter-spacing: 0.08em;
      text-transform: uppercase;
    }
    .bucket {
      display: inline-flex;
      flex: 0 0 auto;
      align-items: center;
      gap: var(--space-2);
      max-width: 200px;
      height: 24px;
      padding: 0 var(--space-3) 0 var(--space-4);
      border: 0;
      border-radius: 999px;
      background: var(--color-active);
      color: var(--color-text);
      font-size: var(--text-sm);
      line-height: 1;
      white-space: nowrap;
      cursor: pointer;
    }
    .bucket.named {
      flex-shrink: 1;
      min-width: 80px;
      font-family: var(--font-mono);
    }
    .bucket-text {
      overflow: hidden;
      text-overflow: ellipsis;
    }
    .bucket-arrow {
      flex: none;
      color: var(--color-text-muted);
    }
    .prefix {
      display: inline-flex;
      align-items: center;
      gap: var(--space-3);
      flex: 0 1 200px;
      min-width: 110px;
      padding: 0 var(--space-4);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-md);
      color: var(--color-text-subtle);
    }
    .prefix input {
      flex: 1;
      min-width: 0;
      height: 26px;
      border: 0;
      background: none;
      color: var(--color-text);
      outline: none;
    }
    .tools {
      display: flex;
      flex: none;
      gap: var(--space-1);
    }
  `,
})
export class PaneHeader {
  readonly pane = input.required<PaneStore>();
  protected readonly actions = inject(PaneActions);
  protected readonly files = inject(PaneFileActions);
  private readonly bookmarks = inject(BookmarksStore);
  private readonly preferences = inject(SessionPreferencesStore);
  private readonly menus = inject(ContextMenuStore);
  private readonly cleaner = inject(UnfinishedUploadsCleaner);

  private readonly filterField = viewChild<ElementRef<HTMLInputElement>>('filterField');

  constructor() {
    effect(() => {
      if (this.pane().filterFocus() > 0) {
        setTimeout(() => this.filterField()?.nativeElement.focus());
      }
    });
  }

  protected readonly s3 = computed(
    () => this.pane().isRemote() && this.pane().session()?.protocol === 's3',
  );
  protected readonly kindIcon = computed<IconName>(() =>
    !this.pane().isRemote() ? 'laptop' : this.s3() ? 'cloud' : 'server',
  );
  protected readonly bucket = computed(() => {
    const session = this.pane().session();
    return session ? bucketAndKey(session, this.pane().path()).bucket : '';
  });
  protected readonly bookmarked = computed(() =>
    this.bookmarks.isBookmarked(this.pane().session()?.connectionId ?? '', this.pane().path()),
  );
  protected readonly bookmarkLabel = computed(() => {
    if (!this.pane().session()?.connectionId) {
      return 'Save the connection to bookmark its folders';
    }
    return this.bookmarked() ? 'Remove the bookmark of this folder' : 'Bookmark this folder';
  });
  protected readonly uploadButton = computed(
    () => this.pane().isRemote() && !!this.pane().session()?.localHidden,
  );

  protected goTo(typed: string): void {
    const pane = this.pane();
    void pane.load(resolveTypedPath(typed, pane.path(), pane.home()));
  }

  protected toggleBookmark(): void {
    const pane = this.pane();
    const session = pane.session();
    if (session?.connectionId) {
      void this.bookmarks.toggle(
        session.connectionId,
        pane.path(),
        baseName(pane.path()) || pane.path(),
      );
    }
  }

  protected closeFilter(): void {
    this.pane().filter.set('');
    this.pane().filterOpen.set(false);
    this.pane().focusRequest.update((count) => count + 1);
  }

  protected toggleHidden(): void {
    void this.preferences.change({ showHidden: !this.preferences.values().showHidden });
  }

  protected bucketMenu(event: MouseEvent): void {
    const pane = this.pane();
    const canList = pane.session()?.capabilities.buckets;
    this.menus.openBelow(event, [
      {
        label: 'All buckets',
        icon: 'database',
        disabled: !canList,
        run: () => void pane.load('/'),
      },
      {
        label: 'Clean up unfinished uploads…',
        icon: 'trash',
        disabled: pane.listsBuckets(),
        run: () => void this.cleaner.clean(pane),
      },
    ]);
  }
}
