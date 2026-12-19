import {
  Component,
  type ElementRef,
  DestroyRef,
  computed,
  inject,
  signal,
  viewChild,
} from '@angular/core';
import { ConfirmationStore } from '@core/dialogs/confirmation-store';
import { PromptStore } from '@core/dialogs/prompt-store';
import { PanelsStore } from '@core/workspace/panels-store';
import { IconButton } from '@shared/icon-button';
import { I18nStore } from '@shared/i18n/i18n-store';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import { AppearanceSettings } from './appearance-settings';
import { ConnectionSettings } from './connection-settings';
import { EditingSettings } from './editing-settings';
import { GeneralSettings } from './general-settings';
import { KeyboardShortcutSettings } from './keyboard-shortcut-settings';
import { NetworkSettings } from './network-settings';
import { NotificationSettings } from './notification-settings';
import { PluginSettings } from './plugin-settings';
import { S3Settings } from './s3-settings';
import { SecuritySettings } from './security-settings';
import { SettingsNavigation } from './settings-navigation';
import { revealSetting } from './settings-reveal';
import type { SettingsMatch } from './settings-search';
import { SETTINGS_SECTIONS, type SettingsSection } from './settings-sections';
import { TransferSettings } from './transfer-settings';

/**
 * The settings, as a page over the window under the title bar. Every control
 * applies at once: there is no Save button.
 */
@Component({
  selector: 'app-settings-dialog',
  imports: [
    TranslatePipe,
    IconButton,
    SettingsNavigation,
    GeneralSettings,
    AppearanceSettings,
    NotificationSettings,
    KeyboardShortcutSettings,
    TransferSettings,
    EditingSettings,
    ConnectionSettings,
    NetworkSettings,
    S3Settings,
    SecuritySettings,
    PluginSettings,
  ],
  host: { '(document:keydown.escape)': 'closeOnEscape($event)' },
  template: `
    <div class="page" role="dialog" aria-modal="true" [attr.aria-label]="'Settings' | t">
      <app-settings-navigation [current]="current()" (picked)="open($event)" (back)="close()" />
      <main>
        <div class="column" [class.wide]="section().wide">
          <header>
            <div>
              <h2>{{ section().label | t }}</h2>
              <p>{{ section().description | t }}</p>
            </div>
            <app-icon-button icon="close" label="Close the settings" (pressed)="close()" />
          </header>
          <div class="body" #body>
            @switch (current()) {
              @case ('general') {
                <app-general-settings />
              }
              @case ('appearance') {
                <app-appearance-settings />
              }
              @case ('notifications') {
                <app-notification-settings />
              }
              @case ('keyboardShortcuts') {
                <app-keyboard-shortcut-settings />
              }
              @case ('transfers') {
                <app-transfer-settings />
              }
              @case ('editing') {
                <app-editing-settings />
              }
              @case ('connections') {
                <app-connection-settings />
              }
              @case ('network') {
                <app-network-settings />
              }
              @case ('s3') {
                <app-s3-settings />
              }
              @case ('security') {
                <app-security-settings />
              }
              @case ('plugins') {
                <app-plugin-settings />
              }
            }
          </div>
        </div>
      </main>
    </div>
  `,
  styleUrl: './settings-dialog.css',
})
export class SettingsDialog {
  protected readonly panels = inject(PanelsStore);
  private readonly confirmations = inject(ConfirmationStore);
  private readonly prompts = inject(PromptStore);
  private readonly i18n = inject(I18nStore);
  protected readonly current = signal<SettingsSection>(
    SETTINGS_SECTIONS.find((section) => section.identifier === this.panels.settingsSection())
      ?.identifier ?? 'general',
  );
  protected readonly section = computed(
    () =>
      SETTINGS_SECTIONS.find((section) => section.identifier === this.current()) ??
      SETTINGS_SECTIONS[0],
  );
  private readonly body = viewChild.required<ElementRef<HTMLElement>>('body');
  private stopRevealing = (): void => undefined;

  constructor() {
    inject(DestroyRef).onDestroy(() => this.stopRevealing());
  }

  /** Opens a page and, when a setting was searched, shows where it is. */
  protected open(match: SettingsMatch): void {
    this.stopRevealing();
    this.current.set(match.section.identifier);
    this.panels.settingsSection.set(match.section.identifier);
    if (match.label) {
      this.stopRevealing = revealSetting(
        this.body().nativeElement,
        this.i18n.t(match.label),
        match.tab,
      );
    }
  }

  protected close(): void {
    this.panels.settingsOpen.set(false);
  }

  /** Escape closes the page, unless a menu or a dialog over it uses it. */
  protected closeOnEscape(event: Event): void {
    if (
      event.defaultPrevented ||
      this.confirmations.pending() ||
      this.prompts.pending() ||
      document.querySelector('app-dialog-frame')
    ) {
      return;
    }
    this.close();
  }
}
