import { Component, computed, inject } from '@angular/core';
import { SessionPreferencesStore } from '@core/settings/session-preferences-store';
import { PaneFileActions } from '@features/file-pane/pane-file-actions';
import { PermissionsEditor, type PermissionsChange } from '@features/file-pane/permissions-editor';
import { isFolder } from '@features/file-pane/pane-sorting';
import { formatDate, formatSize } from '@shared/format';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import { InspectorStore } from './inspector-store';

/** Size, date, owner and permissions of a local, SFTP or FTP entry. */
@Component({
  selector: 'app-file-info',
  imports: [TranslatePipe, PermissionsEditor],
  template: `
    @if (inspector.entry(); as entry) {
      <dl>
        <dt>{{ 'Path' | t }}</dt>
        <dd [attr.title]="entry.path">{{ entry.path }}</dd>
        <dt>{{ 'Kind' | t }}</dt>
        <dd>{{ entry.kind | t }}</dd>
        @if (!folder()) {
          <dt>{{ 'Size' | t }}</dt>
          <dd>{{ size() }}</dd>
        }
        <dt>{{ 'Modified' | t }}</dt>
        <dd>{{ modified() }}</dd>
        @if (entry.owner) {
          <dt>{{ 'Owner' | t }}</dt>
          <dd>{{ entry.owner }}</dd>
        }
        @if (entry.group) {
          <dt>{{ 'Group' | t }}</dt>
          <dd>{{ entry.group }}</dd>
        }
        @if (entry.linkTarget) {
          <dt>{{ 'Points to' | t }}</dt>
          <dd [attr.title]="entry.linkTarget">{{ entry.linkTarget }}</dd>
        }
        @if (entry.permissions) {
          <dt>{{ 'Permissions' | t }}</dt>
          <dd>{{ entry.permissions }}</dd>
        }
      </dl>
      @if (canChangePermissions()) {
        <h4 class="permissions">{{ 'Permissions' | t }}</h4>
        <app-permissions-editor
          [permissions]="entry.permissions"
          [folder]="folder()"
          (applied)="apply($event)"
        />
      }
    }
  `,
  styleUrl: './inspector.css',
  styles: `
    .permissions {
      margin-top: var(--space-7);
    }
  `,
})
export class FileInfo {
  protected readonly inspector = inject(InspectorStore);
  private readonly preferences = inject(SessionPreferencesStore);
  private readonly files = inject(PaneFileActions);
  protected readonly folder = computed(() => {
    const entry = this.inspector.entry();
    return !!entry && isFolder(entry);
  });
  protected readonly size = computed(() =>
    formatSize(this.inspector.entry()?.size ?? 0, this.preferences.sizeUnits()),
  );
  protected readonly modified = computed(() => {
    const value = this.inspector.entry()?.modifiedAt;
    return value ? new Date(value).toLocaleString() || formatDate(value) : '--';
  });
  protected readonly canChangePermissions = computed(() => {
    const pane = this.inspector.pane();
    const entry = this.inspector.entry();
    if (!pane || !entry?.permissions) {
      return false;
    }
    return !pane.isRemote() || !!pane.session()?.capabilities.permissions;
  });

  protected apply(change: PermissionsChange): void {
    const pane = this.inspector.pane();
    const entry = this.inspector.entry();
    if (pane && entry) {
      void this.files.setPermissions(pane, [entry.path], change.mode, change.recursive);
    }
  }
}
