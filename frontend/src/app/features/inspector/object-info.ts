import { Component, computed, inject } from '@angular/core';
import { ToastStore } from '@core/notifications/toast-store';
import { SessionPreferencesStore } from '@core/settings/session-preferences-store';
import { PaneActions } from '@features/file-pane/pane-actions';
import { iconOf, storageClassLabel } from '@features/file-pane/file-icons';
import { copyText } from '@shared/clipboard';
import { formatDate, formatSize } from '@shared/format';
import { Icon } from '@shared/icon';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import { InspectorStore } from './inspector-store';

/** The heading of the inspector and, for S3, the definition list of the object. */
@Component({
  selector: 'app-object-info',
  imports: [Icon, TranslatePipe],
  template: `
    @if (inspector.entry(); as entry) {
      <div class="title">
        <app-icon class="icon" [name]="icon()" [size]="28" />
        <div>
          <strong>{{ entry.name }}</strong>
          <span>{{ subtitle() }}</span>
        </div>
      </div>
      @if (inspector.details(); as details) {
        <dl>
          <dt>{{ 'Key' | t }}</dt>
          <dd [attr.title]="details.key">{{ details.key }}</dd>
          <dt>{{ 'S3 URI' | t }}</dt>
          <dd [attr.title]="details.uri">{{ details.uri }}</dd>
          <dt>{{ 'ETag' | t }}</dt>
          <dd>{{ details.etag }}</dd>
          <dt>{{ 'Content type' | t }}</dt>
          <dd>{{ details.contentType || '--' }}</dd>
          <dt>{{ 'Storage class' | t }}</dt>
          <dd>{{ storageClass() }}</dd>
          <dt>{{ 'Encryption' | t }}</dt>
          <dd>{{ encryption() }}</dd>
          <dt>{{ 'Version' | t }}</dt>
          <dd>{{ details.versionId || '--' }}</dd>
        </dl>
        <div class="actions">
          <button type="button" class="button small" (click)="copyUri(details.uri)">
            <app-icon name="copy" [size]="13" /> {{ 'Copy S3 URI' | t }}
          </button>
          <button type="button" class="button small" (click)="download()">
            <app-icon name="download" [size]="13" /> {{ 'Download' | t }}
          </button>
        </div>
      } @else if (inspector.failure()) {
        <p class="note warning">{{ inspector.failure() }}</p>
      }
    }
  `,
  styleUrl: './inspector.css',
  styles: `
    :host {
      border-top: 0;
    }
    .title {
      display: flex;
      align-items: center;
      gap: var(--space-5);
      margin-bottom: var(--space-6);
    }
    .title div {
      display: grid;
      min-width: 0;
    }
    .title strong {
      overflow: hidden;
      color: var(--color-text-strong);
      text-overflow: ellipsis;
      white-space: nowrap;
    }
    .title span {
      color: var(--color-text-subtle);
      font-size: var(--text-sm);
    }
    .icon {
      color: var(--color-accent);
    }
  `,
})
export class ObjectInfo {
  protected readonly inspector = inject(InspectorStore);
  private readonly preferences = inject(SessionPreferencesStore);
  private readonly actions = inject(PaneActions);
  private readonly toasts = inject(ToastStore);

  protected readonly icon = computed(() => {
    const entry = this.inspector.entry();
    return entry ? iconOf(entry) : 'file';
  });
  protected readonly subtitle = computed(() => {
    const entry = this.inspector.entry();
    if (!entry) {
      return '';
    }
    const size =
      entry.kind === 'file' ? `${formatSize(entry.size, this.preferences.sizeUnits())} · ` : '';
    return `${size}${formatDate(entry.modifiedAt)}`;
  });
  protected readonly storageClass = computed(() =>
    storageClassLabel(this.inspector.details()?.storageClass || 'STANDARD'),
  );
  protected readonly encryption = computed(() => {
    const value = this.inspector.details()?.serverSideEncryption ?? '';
    if (value === 'AES256') {
      return 'SSE-S3 (AES-256)';
    }
    return value === 'aws:kms' ? 'SSE-KMS' : value || 'None';
  });

  protected async copyUri(uri: string): Promise<void> {
    await copyText(uri);
    this.toasts.show('S3 URI copied', 'success');
  }

  protected download(): void {
    const pane = this.inspector.pane();
    const entry = this.inspector.entry();
    if (pane && entry) {
      void this.actions.transfer(pane, [entry]);
    }
  }
}
