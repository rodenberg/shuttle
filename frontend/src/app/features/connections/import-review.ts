import { Component, computed, inject, signal } from '@angular/core';
import { ApplicationService } from '@backend/app';
import {
  Service as ImportersService,
  type Candidate,
  type Discovery,
} from '@backend/features/importers';
import { ToastStore } from '@core/notifications/toast-store';
import { inDesktopHost } from '@core/runtime/desktop-host';
import { PanelsStore } from '@core/workspace/panels-store';
import { DialogFrame } from '@shared/dialog-frame';
import { Icon } from '@shared/icon';
import { connectionBadge, ProtocolBadge } from '@shared/protocol-badge';
import { TranslatePipe } from '@shared/i18n/translate-pipe';

const REVIEW_WIDTH = 680;
const FILE_SOURCE = 'file';

/** Candidates of one source, with what is checked. */
interface SourceGroup {
  source: string;
  label: string;
  path: string;
  candidates: Candidate[];
}

/**
 * The review list of an import: what was found on this computer, with a
 * checkbox each. Nothing is imported before the user presses Import.
 */
@Component({
  selector: 'app-import-review',
  imports: [DialogFrame, Icon, ProtocolBadge, TranslatePipe],
  templateUrl: './import-review.html',
  styleUrl: './import-review.css',
})
export class ImportReview {
  protected readonly badge = connectionBadge;
  private readonly panels = inject(PanelsStore);
  private readonly toasts = inject(ToastStore);
  protected readonly width = REVIEW_WIDTH;
  protected readonly groups = signal<SourceGroup[]>([]);
  protected readonly selected = signal<Set<string>>(new Set());
  protected readonly loading = signal(true);
  protected readonly importing = signal(false);
  protected readonly count = computed(() => this.selected().size);

  constructor() {
    void this.discover();
  }

  protected key(group: SourceGroup, candidate: Candidate): string {
    return `${group.source}|${group.path}|${candidate.key}`;
  }

  protected toggle(group: SourceGroup, candidate: Candidate): void {
    const key = this.key(group, candidate);
    this.selected.update((selected) => {
      const next = new Set(selected);
      if (next.has(key)) {
        next.delete(key);
      } else {
        next.add(key);
      }
      return next;
    });
  }

  protected toggleGroup(group: SourceGroup, checked: boolean): void {
    this.selected.update((selected) => {
      const next = new Set(selected);
      for (const candidate of group.candidates) {
        if (checked) {
          next.add(this.key(group, candidate));
        } else {
          next.delete(this.key(group, candidate));
        }
      }
      return next;
    });
  }

  protected groupChecked(group: SourceGroup): boolean {
    return group.candidates.every((candidate) => this.selected().has(this.key(group, candidate)));
  }

  protected async chooseFile(): Promise<void> {
    if (!inDesktopHost()) {
      return;
    }
    try {
      const path = await ApplicationService.ChooseFile(
        'Choose a sitemanager.xml, a .duck file or an export',
        '',
      );
      if (!path) {
        return;
      }
      const candidates = (await ImportersService.PreviewFile(path)) ?? [];
      const group: SourceGroup = {
        source: FILE_SOURCE,
        label: path.split('/').pop() ?? path,
        path,
        candidates,
      };
      this.groups.update((groups) => [
        ...groups.filter((existing) => existing.path !== path),
        group,
      ]);
      this.selectNew([group]);
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }

  protected async import(): Promise<void> {
    this.importing.set(true);
    let imported = 0;
    const failures: string[] = [];
    try {
      for (const group of this.groups()) {
        const keys = group.candidates
          .filter((candidate) => this.selected().has(this.key(group, candidate)))
          .map((candidate) => candidate.key);
        if (keys.length === 0 || !inDesktopHost()) {
          continue;
        }
        const result = await ImportersService.Import(group.source, group.path, keys);
        imported += result.imported;
        failures.push(...(result.failures ?? []));
      }
      this.toasts.show(
        `Imported ${imported} ${imported === 1 ? 'connection' : 'connections'}`,
        failures.length ? 'warning' : 'success',
      );
      for (const failure of failures) {
        this.toasts.show(failure, 'error');
      }
      this.close();
    } catch (error) {
      this.toasts.showFailure(error);
    } finally {
      this.importing.set(false);
    }
  }

  protected close(): void {
    this.panels.importOpen.set(false);
  }

  private async discover(): Promise<void> {
    if (!inDesktopHost()) {
      this.loading.set(false);
      return;
    }
    try {
      const found: Discovery[] = ((await ImportersService.Discover()) ?? []).filter(
        (discovery) => discovery.count > 0,
      );
      const groups = await Promise.all(
        found.map(async (discovery) => ({
          source: discovery.source,
          label: discovery.label,
          path: '',
          candidates: (await ImportersService.Preview(discovery.source)) ?? [],
        })),
      );
      this.groups.set(groups.filter((group) => group.candidates.length > 0));
      this.selectNew(this.groups());
    } catch (error) {
      this.toasts.showFailure(error);
    } finally {
      this.loading.set(false);
    }
  }

  /** Checks what is not already saved. */
  private selectNew(groups: SourceGroup[]): void {
    this.selected.update((selected) => {
      const next = new Set(selected);
      for (const group of groups) {
        for (const candidate of group.candidates) {
          if (!candidate.alreadyExists) {
            next.add(this.key(group, candidate));
          }
        }
      }
      return next;
    });
  }
}
