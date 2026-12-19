import { Component, inject, output } from '@angular/core';
import type { RemoteEdit } from '@backend/domain';
import { ConfirmationStore } from '@core/dialogs/confirmation-store';
import { EditsStore } from '@core/editing/edits-store';
import { ToastStore } from '@core/notifications/toast-store';
import { formatDate, isSetTime } from '@shared/format';
import { IconButton } from '@shared/icon-button';
import { TranslatePipe } from '@shared/i18n/translate-pipe';

/** The files open for editing, opened from the status bar pill. */
@Component({
  selector: 'app-editing-popover',
  imports: [IconButton, TranslatePipe],
  host: { '(document:keydown.escape)': 'closed.emit()' },
  templateUrl: './editing-popover.html',
  styleUrl: './editing-popover.css',
})
export class EditingPopover {
  readonly closed = output<void>();
  protected readonly edits = inject(EditsStore);
  private readonly confirmations = inject(ConfirmationStore);
  private readonly toasts = inject(ToastStore);

  protected state(edit: RemoteEdit): string {
    if (edit.uploading) {
      return 'Uploading…';
    }
    if (edit.failure) {
      return edit.failure;
    }
    if (edit.unsaved) {
      return 'Changed since the last upload';
    }
    return isSetTime(edit.lastUploadedAt)
      ? `Uploaded ${formatDate(edit.lastUploadedAt)}`
      : `Opened ${formatDate(edit.openedAt)}`;
  }

  protected async upload(edit: RemoteEdit): Promise<void> {
    try {
      await this.edits.upload(edit.id);
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }

  protected async stop(edit: RemoteEdit): Promise<void> {
    if (edit.unsaved) {
      const confirmed = await this.confirmations.ask({
        title: 'Stop editing?',
        message: `Your changes to ${edit.remotePath} are not on the server. The local copy is removed.`,
        confirmLabel: 'Stop without uploading',
        tone: 'danger',
      });
      if (!confirmed) {
        return;
      }
    }
    await this.edits.stop(edit.id);
    if (this.edits.count() === 0) {
      this.closed.emit();
    }
  }
}
