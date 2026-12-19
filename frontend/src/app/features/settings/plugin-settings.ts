import { Component } from '@angular/core';
import { TranslatePipe } from '@shared/i18n/translate-pipe';

/** Plugins come in version 1.1; themes already work from the themes folder. */
@Component({
  selector: 'app-plugin-settings',
  imports: [TranslatePipe],
  template: `
    <div class="card">
      <div class="row">
        <span class="row-text">
          <span class="row-label">{{ 'Plugins come in version 1.1' | t }}</span>
          <span class="row-hint">{{
            'Declarative plugins will add themes, stylesheets, status bar items and commands. Until then, themes are JSON files in the themes folder, listed under Appearance.'
              | t
          }}</span>
        </span>
      </div>
    </div>
  `,
  styleUrl: './settings-card.css',
  styles: `
    :host {
      display: block;
    }
  `,
})
export class PluginSettings {}
