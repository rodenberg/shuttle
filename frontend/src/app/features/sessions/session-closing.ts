import { inject, Injectable } from '@angular/core';
import type { Session } from '@backend/domain';
import { ConfirmationStore } from '@core/dialogs/confirmation-store';
import { EditsStore } from '@core/editing/edits-store';
import { SessionsStore } from '@core/sessions/sessions-store';
import { TransfersStore } from '@core/transfers/transfers-store';

/**
 * Closes a tab: transfers running for it keep running in the background
 * unless the user cancels them, and files open for editing are dropped after
 * a confirmation when some are unsaved to the server.
 */
@Injectable({ providedIn: 'root' })
export class SessionClosing {
  private readonly sessions = inject(SessionsStore);
  private readonly transfers = inject(TransfersStore);
  private readonly edits = inject(EditsStore);
  private readonly confirmations = inject(ConfirmationStore);

  async close(session: Session): Promise<void> {
    const lists = this.transfers.lists();
    const running = [...lists.active, ...lists.queued].filter(
      (transfer) => transfer.sessionId === session.id,
    );
    let cancel = false;
    if (running.length > 0) {
      const choice = await this.confirmations.choose({
        title: 'Close the tab',
        message: `${running.length} ${running.length === 1 ? 'transfer is' : 'transfers are'} still running for ${session.name}. Keep them running in the background, or cancel them?`,
        confirmLabel: 'Keep running',
        alternativeLabel: 'Cancel them',
        tone: 'primary',
      });
      if (choice === 'cancelled') {
        return;
      }
      cancel = choice === 'alternative';
    }
    const unsaved = this.edits.ofSession(session.id).filter((edit) => edit.unsaved);
    if (unsaved.length > 0) {
      const confirmed = await this.confirmations.ask({
        title: 'Close the tab',
        message: `${unsaved.length} edited ${unsaved.length === 1 ? 'file has' : 'files have'} changes not uploaded to ${session.name}. Close anyway and drop the local copies?`,
        confirmLabel: 'Close',
        tone: 'danger',
      });
      if (!confirmed) {
        return;
      }
    }
    if (cancel) {
      await Promise.all(running.map((transfer) => this.transfers.cancel(transfer.id)));
    }
    await this.sessions.close(session.id);
  }
}
