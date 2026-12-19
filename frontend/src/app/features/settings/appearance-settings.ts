import { Component, inject } from '@angular/core';
import { SessionPreferencesStore } from '@core/settings/session-preferences-store';
import type { AppearancePreference } from '@core/theme/theme-definition';
import { ThemeStore } from '@core/theme/theme-store';
import { PanelsStore } from '@core/workspace/panels-store';
import { SegmentedControl, type SegmentOption } from '@shared/segmented-control';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import { FontSettings } from './font-settings';
import { FontSizeCard } from './font-size-card';
import { MotionCard } from './motion-card';
import { ThemePicker } from './theme-picker';

/** Light, dark or the appearance of the system. */
export const APPEARANCE_OPTIONS: SegmentOption<AppearancePreference>[] = [
  { value: 'system', label: 'System', icon: 'monitor' },
  { value: 'light', label: 'Light', icon: 'sun' },
  { value: 'dark', label: 'Dark', icon: 'moon' },
];

const DENSITY_OPTIONS: SegmentOption<'comfortable' | 'compact'>[] = [
  { value: 'comfortable', label: 'Comfortable' },
  { value: 'compact', label: 'Compact' },
];

/** Appearance, font size, motion, themes, fonts and the file lists. */
@Component({
  selector: 'app-appearance-settings',
  imports: [TranslatePipe, SegmentedControl, FontSizeCard, MotionCard, ThemePicker, FontSettings],
  template: `
    <app-segmented-control
      [options]="options"
      [value]="themeStore.preference()"
      (valueChange)="themeStore.setPreference($event)"
    />
    <app-font-size-card />
    <app-motion-card />
    <app-theme-picker />
    <app-font-settings />
    <section>
      <h3 class="card-title">{{ 'File lists' | t }}</h3>
      <div class="card">
        <div class="row">
          <span class="row-text">
            <span class="row-label">{{ 'Row density' | t }}</span>
            <span class="row-hint">{{ 'Comfortable or compact rows in the file lists' | t }}</span>
          </span>
          <app-segmented-control
            [options]="densityOptions"
            [value]="panels.density()"
            (valueChange)="panels.setDensity($event)"
          />
        </div>
        <label class="row">
          <span class="row-text">
            <span class="row-label">{{ 'Folders first' | t }}</span>
            <span class="row-hint">{{ 'Folders before files, whatever the sort' | t }}</span>
          </span>
          <input
            type="checkbox"
            class="switch"
            [checked]="preferences.values().foldersFirst"
            (change)="preferences.change({ foldersFirst: $any($event.target).checked })"
          />
        </label>
      </div>
    </section>
  `,
  styleUrls: ['./settings-section.css', './settings-card.css'],
})
export class AppearanceSettings {
  protected readonly themeStore = inject(ThemeStore);
  protected readonly panels = inject(PanelsStore);
  protected readonly preferences = inject(SessionPreferencesStore);
  protected readonly options = APPEARANCE_OPTIONS;
  protected readonly densityOptions = DENSITY_OPTIONS;
}
