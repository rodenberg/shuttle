import { Component, computed, input, output } from '@angular/core';
import type { Entry } from '@backend/domain';
import { formatDate, formatSize, type SizeUnits } from '@shared/format';
import { Icon } from '@shared/icon';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import { iconOf, isArchived, storageClassLabel } from './file-icons';
import { RenameField } from './rename-field';
import { isFolder } from './pane-sorting';

/** The extra column of a pane: permissions, storage class or none. */
export type ExtraColumn = 'permissions' | 'storageClass' | 'none';

/** One row of a file list. */
@Component({
  selector: 'app-file-row',
  imports: [Icon, TranslatePipe, RenameField],
  host: {
    '[class.selected]': 'selected()',
    '[class.cursor]': 'cursor()',
    '[class.folder]': 'folder()',
    '[class.odd-key]': 'oddKey()',
  },
  template: `
    <span class="name">
      <app-icon class="icon" [name]="icon()" [size]="16" />
      @if (renaming()) {
        <app-rename-field [name]="entry().name" (done)="renamed.emit($event)" />
      } @else {
        <span
          class="text"
          [attr.title]="entry().linkTarget ? '→ ' + entry().linkTarget : entry().name"
          >{{ entry().name }}</span
        >
        @if (entry().kind === 'link') {
          <app-icon class="link" name="right" [size]="12" />
        }
        @if (archived()) {
          <span class="archived"
            ><app-icon name="hourglass" [size]="11" /> {{ 'Archived' | t }}</span
          >
        }
        @if (progress() !== undefined) {
          <span class="progress"><span [style.width.%]="(progress() ?? 0) * 100"></span></span>
        }
      }
    </span>
    <span class="size">{{ size() }}</span>
    <span class="date">{{ date() }}</span>
    @if (extra() !== 'none') {
      <span class="extra">{{ extraText() }}</span>
    }
  `,
  styleUrl: './file-row.css',
})
export class FileRow {
  readonly entry = input.required<Entry>();
  readonly selected = input(false);
  readonly cursor = input(false);
  readonly renaming = input(false);
  readonly extra = input<ExtraColumn>('none');
  readonly units = input<SizeUnits>('decimal');
  /** The share transferred of an in-flight file, from 0 to 1. */
  readonly progress = input<number | undefined>(undefined);
  readonly renamed = output<string>();

  protected readonly folder = computed(() => isFolder(this.entry()));
  protected readonly icon = computed(() => iconOf(this.entry()));
  protected readonly archived = computed(() => isArchived(this.entry()));
  /** An S3 key ending with a slash that has a size: listed, but only downloadable from the menu. */
  protected readonly oddKey = computed(
    () => this.entry().kind === 'file' && this.entry().name.endsWith('/'),
  );
  protected readonly size = computed(() =>
    this.folder() ? '--' : formatSize(this.entry().size, this.units()),
  );
  protected readonly date = computed(() => formatDate(this.entry().modifiedAt));
  protected readonly extraText = computed(() => {
    const entry = this.entry();
    if (this.extra() === 'permissions') {
      return entry.permissions || '--';
    }
    return this.folder() ? '--' : storageClassLabel(entry.storageClass || 'STANDARD');
  });
}
