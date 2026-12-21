import { Component, computed, ElementRef, inject, signal } from '@angular/core';
import { ApplicationService } from '@backend/app';
import { Service as ConnectionsService, type TestResult } from '@backend/features/connections';
import { ConnectionsStore } from '@core/connections/connections-store';
import { ToastStore } from '@core/notifications/toast-store';
import { inDesktopHost } from '@core/runtime/desktop-host';
import { SessionsStore } from '@core/sessions/sessions-store';
import { PanelsStore } from '@core/workspace/panels-store';
import { DialogFrame } from '@shared/dialog-frame';
import { Icon } from '@shared/icon';
import { IconButton } from '@shared/icon-button';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import { SegmentedControl, type SegmentOption } from '@shared/segmented-control';
import { SelectMenu, type SelectMenuOption } from '@shared/select-menu';
import { AdvancedFields } from './advanced-fields';
import { ColorPicker } from './color-picker';
import { ConnectionActions } from './connection-actions';
import {
  applyProvider,
  fromConnection,
  fromQuickSession,
  newDraft,
  switchProtocol,
  toConnection,
  toSecrets,
  validate,
  withConnection,
  withS3,
  type ConnectionDraft,
  type DraftField,
  type DraftProtocol,
} from './connection-draft';
import { FTPFields } from './ftp-fields';
import { S3Fields } from './s3-fields';
import { SFTPFields } from './sftp-fields';
import { TestResultNote } from './test-result';

const EDITOR_WIDTH = 640;

/** The choices at the top of the editor: the protocols, and R2 as S3 on Cloudflare R2. */
type EditorChoice = DraftProtocol | 'r2';
const FIELD_ORDER: DraftField[] = [
  'name',
  'host',
  'port',
  'keyFile',
  'region',
  'accountId',
  'endpoint',
  'accessKeyId',
  'profile',
  'maximumTransfers',
];

/** The dialog that creates and edits a saved connection. */
@Component({
  selector: 'app-connection-editor',
  imports: [
    DialogFrame,
    TranslatePipe,
    Icon,
    IconButton,
    SegmentedControl,
    SelectMenu,
    SFTPFields,
    FTPFields,
    S3Fields,
    AdvancedFields,
    ColorPicker,
    TestResultNote,
  ],
  templateUrl: './connection-editor.html',
  styleUrl: './connection-editor.css',
})
export class ConnectionEditor {
  private readonly panels = inject(PanelsStore);
  private readonly connections = inject(ConnectionsStore);
  private readonly sessions = inject(SessionsStore);
  private readonly actions = inject(ConnectionActions);
  private readonly toasts = inject(ToastStore);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);

  protected readonly width = EDITOR_WIDTH;
  protected readonly draft = signal<ConnectionDraft>(this.initialDraft());
  protected readonly editing = computed(() => this.draft().connection.id !== '');
  protected readonly touched = signal<Set<DraftField>>(new Set());
  protected readonly saveAttempted = signal(false);
  protected readonly busy = signal(false);
  protected readonly testing = signal(false);
  protected readonly testResult = signal<TestResult | undefined>(undefined);

  protected readonly protocols: SegmentOption<EditorChoice>[] = [
    { value: 'sftp', label: 'SFTP', icon: 'terminal' },
    { value: 'ftp', label: 'FTP', icon: 'server' },
    { value: 's3', label: 'S3', icon: 'cloud' },
    { value: 'r2', label: 'R2', icon: 'globe' },
  ];
  protected readonly protocol = computed(() => this.draft().connection.protocol as DraftProtocol);
  protected readonly choice = computed<EditorChoice>(() =>
    this.protocol() === 's3' && this.draft().s3.provider === 'r2' ? 'r2' : this.protocol(),
  );
  protected readonly folderOptions = computed<SelectMenuOption<string>[]>(() => [
    { value: '', label: 'No folder' },
    ...this.connections.folders().map((folder) => ({ value: folder.id, label: folder.name })),
  ]);
  private readonly allProblems = computed(() => {
    const draft = this.draft();
    const others = this.connections
      .connections()
      .filter((connection) => connection.id !== draft.connection.id)
      .map((connection) => connection.name);
    return validate(draft, others, this.connections.providers());
  });
  protected readonly problems = computed(() => {
    const all = this.allProblems();
    if (this.saveAttempted()) {
      return all;
    }
    const shown: Partial<Record<DraftField, string>> = {};
    for (const field of this.touched()) {
      if (all[field]) {
        shown[field] = all[field];
      }
    }
    return shown;
  });
  protected readonly title = computed(() =>
    this.editing() ? `Edit ${this.draft().connection.name || 'connection'}` : 'New connection',
  );
  protected readonly colorHint = computed(() =>
    this.draft().connection.color === 'red'
      ? 'Red marks production: its tab and status bar carry the color.'
      : 'The tab, the sidebar row and the status bar carry the color.',
  );

  constructor() {
    void this.connections.loadEditorData();
    void this.loadSaved();
  }

  protected setProtocol(choice: EditorChoice): void {
    const protocol: DraftProtocol = choice === 'r2' ? 's3' : choice;
    let draft = switchProtocol(this.draft(), protocol);
    if (protocol === 's3') {
      // R2 is S3 with the Cloudflare R2 provider; S3 leaves R2 for AWS.
      const provider = choice === 'r2' ? 'r2' : draft.s3.provider === 'r2' ? 'aws' : '';
      draft = provider ? this.withProvider(draft, provider) : draft;
    }
    this.draft.set(draft);
    this.testResult.set(undefined);
  }

  private withProvider(draft: ConnectionDraft, identifier: string): ConnectionDraft {
    const preset = this.connections.providers().find((provider) => provider.id === identifier);
    return preset ? applyProvider(draft, preset) : withS3(draft, { provider: identifier });
  }

  protected setName(name: string): void {
    this.draft.set(withConnection(this.draft(), { name }));
  }

  protected set(partial: Partial<ConnectionDraft['connection']>): void {
    this.draft.set(withConnection(this.draft(), partial));
  }

  protected touch(field: DraftField): void {
    this.touched.update((fields) => new Set(fields).add(field));
  }

  protected async chooseLocalFolder(): Promise<void> {
    if (!inDesktopHost()) {
      return;
    }
    const [folder] =
      (await ApplicationService.ChooseFiles(
        'Local start folder',
        this.draft().connection.localStartPath,
        true,
      )) ?? [];
    if (folder) {
      this.set({ localStartPath: folder });
    }
  }

  protected async test(): Promise<void> {
    if (!this.checkProblems() || !inDesktopHost()) {
      return;
    }
    this.testing.set(true);
    this.testResult.set(undefined);
    try {
      this.testResult.set(
        await ConnectionsService.TestSettings(toConnection(this.draft()), toSecrets(this.draft())),
      );
    } catch (error) {
      this.toasts.showFailure(error);
    } finally {
      this.testing.set(false);
    }
  }

  protected async save(connect: boolean): Promise<void> {
    if (!this.checkProblems()) {
      return;
    }
    this.busy.set(true);
    try {
      if (inDesktopHost()) {
        const saved = await ConnectionsService.SaveConnection(
          toConnection(this.draft()),
          toSecrets(this.draft()),
        );
        await this.connections.refresh();
        if (connect) {
          const replaced = this.replacedQuickTab();
          await this.sessions.open(saved.id);
          if (replaced) {
            await this.sessions.close(replaced);
          }
        }
      }
      this.close();
    } catch (error) {
      this.toasts.showFailure(error);
    } finally {
      this.busy.set(false);
    }
  }

  protected async delete(): Promise<void> {
    if (await this.actions.delete(toConnection(this.draft()))) {
      this.close();
    }
  }

  protected close(): void {
    this.panels.closeEditor();
  }

  /**
   * The quick tab the editor was opened from, when it is not connected: the
   * saved connection's tab takes its place.
   */
  private replacedQuickTab(): string | undefined {
    const identifier = this.panels.editorTarget()?.fromSessionId;
    const quick = this.sessions.sessions().find((session) => session.id === identifier);
    return quick && quick.quick && quick.state !== 'connected' ? quick.id : undefined;
  }

  /** Shows every problem and moves the focus to the first one. */
  private checkProblems(): boolean {
    this.saveAttempted.set(true);
    const problems = this.allProblems();
    const first = FIELD_ORDER.find((field) => problems[field]);
    if (!first) {
      return true;
    }
    setTimeout(() =>
      this.host.nativeElement
        .querySelector<HTMLElement>(`[data-field='${first}'] input, [data-field='${first}'] button`)
        ?.focus(),
    );
    return false;
  }

  private initialDraft(): ConnectionDraft {
    const target = this.panels.editorTarget() ?? {};
    const saved = target.connectionId ? this.connections.byId(target.connectionId) : undefined;
    if (saved) {
      return fromConnection(saved);
    }
    const quick = target.fromSessionId
      ? this.sessions.sessions().find((session) => session.id === target.fromSessionId)
      : undefined;
    if (quick) {
      return withConnection(fromQuickSession(quick), { starred: !!target.starred });
    }
    const protocol = (target.protocol as DraftProtocol) || 'sftp';
    let draft = newDraft(protocol);
    if (protocol === 's3' && target.profile) {
      draft = withS3(withConnection(draft, { authentication: 'profile' }), {
        profile: target.profile,
      });
    }
    return draft;
  }

  /** Reads the saved connection again, for hasSecret and changes made elsewhere. */
  private async loadSaved(): Promise<void> {
    const identifier = this.panels.editorTarget()?.connectionId;
    if (!identifier || !inDesktopHost()) {
      return;
    }
    try {
      this.draft.set(fromConnection(await ConnectionsService.Connection(identifier)));
    } catch (error) {
      this.toasts.showFailure(error);
      this.close();
    }
  }
}
