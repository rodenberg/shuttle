import { Component, computed, inject, model, signal } from '@angular/core';
import type { S3Options } from '@backend/domain';
import { ConnectionsStore } from '@core/connections/connections-store';
import { Icon } from '@shared/icon';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import { SelectMenu, type SelectMenuOption } from '@shared/select-menu';
import {
  advancedSummary,
  withConnection,
  withS3,
  type ConnectionDraft,
  type DraftProtocol,
} from './connection-draft';

const ENCODINGS: SelectMenuOption<string>[] = [
  { value: 'utf-8', label: 'UTF-8' },
  { value: 'windows-1252', label: 'Windows-1252' },
  { value: 'iso-8859-1', label: 'ISO-8859-1 (Latin-1)' },
];
const ADDRESSING: SelectMenuOption<string>[] = [
  { value: 'auto', label: 'Automatic' },
  { value: 'virtual', label: 'Virtual-hosted' },
  { value: 'path', label: 'Path style' },
];
const TEMPORARY_NAME: SelectMenuOption<string>[] = [
  { value: 'default', label: 'As in the settings' },
  { value: 'on', label: 'Always' },
  { value: 'off', label: 'Never (servers that forbid rename)' },
];
const MAXIMUM_TRANSFERS = 10;

/** The Advanced part of the editor, collapsed by default with a summary. */
@Component({
  selector: 'app-advanced-fields',
  imports: [Icon, TranslatePipe, SelectMenu],
  templateUrl: './advanced-fields.html',
  styleUrl: './advanced-fields.css',
})
export class AdvancedFields {
  readonly draft = model.required<ConnectionDraft>();
  private readonly connections = inject(ConnectionsStore);
  protected readonly open = signal(false);
  protected readonly encodings = ENCODINGS;
  protected readonly addressing = ADDRESSING;
  protected readonly temporaryNameOptions = TEMPORARY_NAME;
  protected readonly maximumTransfers = MAXIMUM_TRANSFERS;

  protected readonly protocol = computed(() => this.draft().connection.protocol as DraftProtocol);
  protected readonly summary = computed(() => advancedSummary(this.protocol()));
  protected readonly preset = computed(() =>
    this.connections.providers().find((provider) => provider.id === this.draft().s3.provider),
  );
  protected readonly jumpHosts = computed<SelectMenuOption<string>[]>(() => [
    { value: '', label: 'None' },
    ...this.connections
      .connections()
      .filter(
        (connection) =>
          connection.protocol === 'sftp' && connection.id !== this.draft().connection.id,
      )
      .map((connection) => ({ value: connection.id, label: connection.name })),
  ]);
  protected readonly storageClasses = computed<SelectMenuOption<string>[]>(() => [
    { value: '', label: 'Default' },
    ...(this.preset()?.storageClasses ?? []).map((value) => ({ value, label: value })),
  ]);
  protected readonly encryptions = computed<SelectMenuOption<string>[]>(() => [
    { value: '', label: 'None' },
    ...(this.preset()?.encryptions ?? []).map((value) => ({
      value,
      label: value === 'AES256' ? 'SSE-S3 (AES-256)' : 'SSE-KMS',
    })),
  ]);
  protected readonly acls = computed<SelectMenuOption<string>[]>(() => [
    { value: '', label: 'None' },
    ...(this.preset()?.acls ?? []).map((value) => ({ value, label: value })),
  ]);
  protected readonly temporaryName = computed(() => {
    const draft = this.draft();
    const value =
      this.protocol() === 'sftp'
        ? draft.sftp.uploadUnderTemporaryName
        : draft.ftp.uploadUnderTemporaryName;
    return value === null || value === undefined ? 'default' : value ? 'on' : 'off';
  });

  protected setSFTP(partial: Partial<ConnectionDraft['sftp']>): void {
    this.draft.update((draft) => ({ ...draft, sftp: { ...draft.sftp, ...partial } }));
  }

  protected setFTP(partial: Partial<ConnectionDraft['ftp']>): void {
    this.draft.update((draft) => ({ ...draft, ftp: { ...draft.ftp, ...partial } }));
  }

  protected setS3(partial: Partial<S3Options>): void {
    this.draft.set(withS3(this.draft(), partial));
  }

  protected setTemporaryName(choice: string): void {
    const value = choice === 'default' ? null : choice === 'on';
    if (this.protocol() === 'sftp') {
      this.setSFTP({ uploadUnderTemporaryName: value });
    } else {
      this.setFTP({ uploadUnderTemporaryName: value });
    }
  }

  protected setMaximumTransfers(text: string): void {
    const value = Number.parseInt(text, 10);
    this.draft.set(
      withConnection(this.draft(), { maximumTransfers: Number.isNaN(value) ? 0 : value }),
    );
  }

  protected setKeepAlive(text: string): void {
    const value = Number.parseInt(text, 10);
    this.setSFTP({ keepAliveSeconds: Number.isNaN(value) ? 0 : Math.max(0, value) });
  }
}
