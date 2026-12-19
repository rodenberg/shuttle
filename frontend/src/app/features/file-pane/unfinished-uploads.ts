import { inject, Injectable } from '@angular/core';
import { Service as SessionsService } from '@backend/features/sessions';
import { ConfirmationStore } from '@core/dialogs/confirmation-store';
import { ToastStore } from '@core/notifications/toast-store';
import { inDesktopHost } from '@core/runtime/desktop-host';
import { SessionPreferencesStore } from '@core/settings/session-preferences-store';
import { formatSize } from '@shared/format';
import type { PaneStore } from './pane-store';

/**
 * Lists the incomplete multipart uploads of a bucket older than a day and
 * removes them after a confirmation, so their parts stop costing money.
 */
@Injectable({ providedIn: 'root' })
export class UnfinishedUploadsCleaner {
  private readonly confirmations = inject(ConfirmationStore);
  private readonly toasts = inject(ToastStore);
  private readonly preferences = inject(SessionPreferencesStore);

  async clean(pane: PaneStore): Promise<void> {
    if (!inDesktopHost()) {
      return;
    }
    try {
      const uploads =
        (await SessionsService.UnfinishedUploads(pane.sessionId(), pane.path())) ?? [];
      if (uploads.length === 0) {
        this.toasts.show('No unfinished uploads older than a day', 'success');
        return;
      }
      const total = uploads.reduce((sum, upload) => sum + upload.size, 0);
      const names = uploads
        .slice(0, 3)
        .map((upload) => upload.key)
        .join(', ');
      const more = uploads.length > 3 ? ` and ${uploads.length - 3} more` : '';
      const confirmed = await this.confirmations.ask({
        title: 'Clean up unfinished uploads',
        message: `Remove ${uploads.length} unfinished uploads (${formatSize(total, this.preferences.sizeUnits())}): ${names}${more}? Their parts are deleted.`,
        confirmLabel: 'Remove',
        tone: 'danger',
      });
      if (confirmed) {
        await SessionsService.AbortUploads(pane.sessionId(), pane.path(), uploads);
        this.toasts.show(`${uploads.length} unfinished uploads removed`, 'success');
      }
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }
}
