import { Component, computed, inject } from '@angular/core';
import { Service as SessionsService } from '@backend/features/sessions';
import { ContextMenuStore } from '@core/dialogs/context-menu-store';
import { PromptStore } from '@core/dialogs/prompt-store';
import { ToastStore } from '@core/notifications/toast-store';
import { inDesktopHost } from '@core/runtime/desktop-host';
import { PaneFileActions } from '@features/file-pane/pane-file-actions';
import { isArchived, storageClassLabel } from '@features/file-pane/file-icons';
import { resolveTypedPath } from '@features/file-pane/pane-paths';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import { InspectorStore } from './inspector-store';

/** The actions that change S3 objects: storage class, rename, copy, delete. */
@Component({
  selector: 'app-object-change',
  imports: [TranslatePipe],
  template: `
    <h4>{{ 'Change' | t }}</h4>
    <div class="actions">
      @if (storageClasses().length > 0) {
        <button type="button" class="button small" (click)="storageClassMenu($event)">
          {{ 'Storage class…' | t }}
        </button>
      }
      @if (single()) {
        <button type="button" class="button small" (click)="rename()">{{ 'Rename' | t }}</button>
      }
      <button type="button" class="button small" (click)="copyTo()">{{ 'Copy to…' | t }}</button>
      <button type="button" class="button small danger" (click)="remove()">
        {{ 'Delete' | t }}
      </button>
    </div>
    @if (archived()) {
      <p class="note">
        {{
          'This object is archived. Restoring archived objects is not available in Shuttle yet: use the console of your provider.'
            | t
        }}
      </p>
    }
  `,
  styleUrl: './inspector.css',
})
export class ObjectChange {
  private readonly inspector = inject(InspectorStore);
  private readonly files = inject(PaneFileActions);
  private readonly menus = inject(ContextMenuStore);
  private readonly prompts = inject(PromptStore);
  private readonly toasts = inject(ToastStore);
  protected readonly single = computed(() => this.inspector.entries().length === 1);
  protected readonly storageClasses = computed(
    () => this.inspector.session()?.capabilities.storageClasses ?? [],
  );
  protected readonly archived = computed(() =>
    this.inspector.entries().some((entry) => isArchived(entry)),
  );

  protected storageClassMenu(event: MouseEvent): void {
    this.menus.openBelow(
      event,
      this.storageClasses().map((storageClass) => ({
        label: storageClassLabel(storageClass),
        run: () => void this.setStorageClass(storageClass),
      })),
    );
  }

  protected rename(): void {
    const pane = this.inspector.pane();
    if (pane) {
      this.files.startRename(pane);
    }
  }

  protected async copyTo(): Promise<void> {
    const pane = this.inspector.pane();
    const entries = this.inspector.entries();
    if (!pane || entries.length === 0) {
      return;
    }
    const typed = await this.prompts.ask({
      title: 'Copy to',
      label: 'Folder or prefix',
      initialValue: pane.path(),
      confirmLabel: 'Copy',
    });
    if (!typed || !inDesktopHost()) {
      return;
    }
    try {
      await SessionsService.Copy(
        pane.sessionId(),
        entries.map((entry) => entry.path),
        resolveTypedPath(typed, pane.path(), ''),
      );
      this.toasts.show('Copied on the server', 'success');
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }

  protected remove(): void {
    const pane = this.inspector.pane();
    if (pane) {
      void this.files.delete(pane);
    }
  }

  private async setStorageClass(storageClass: string): Promise<void> {
    const pane = this.inspector.pane();
    if (!pane || !inDesktopHost()) {
      return;
    }
    try {
      await SessionsService.SetStorageClass(
        pane.sessionId(),
        this.inspector.entries().map((entry) => entry.path),
        storageClass,
      );
      this.toasts.show(`Storage class set to ${storageClassLabel(storageClass)}`, 'success');
      this.inspector.reload();
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }
}
