import { Component, computed, input } from '@angular/core';

/**
 * Code points of the Phosphor icon font, bundled with the application. The
 * comment gives the Phosphor name of each icon.
 */
const ICON_GLYPHS = {
  plus: '\u{e3d4}', // plus
  minus: '\u{e32a}', // minus
  close: '\u{e4f6}', // x
  play: '\u{e3d0}', // play
  pause: '\u{e39e}', // pause
  trash: '\u{e4a6}', // trash
  chevronRight: '\u{e13a}', // caret-right
  chevronDown: '\u{e136}', // caret-down
  chevronLeft: '\u{e138}', // caret-left
  more: '\u{e1fe}', // dots-three
  file: '\u{e230}', // file
  fileText: '\u{e23a}', // file-text
  fileZip: '\u{e958}', // file-zip
  fileImage: '\u{ea24}', // file-image
  fileCode: '\u{e914}', // file-code
  folder: '\u{e24a}', // folder
  folderPlus: '\u{e258}', // folder-plus
  folderOpen: '\u{e256}', // folder-open
  settings: '\u{e272}', // gear-six
  search: '\u{e30c}', // magnifying-glass
  filter: '\u{e268}', // funnel-simple
  check: '\u{e182}', // check
  up: '\u{e08e}', // arrow-up
  down: '\u{e03e}', // arrow-down
  right: '\u{e06c}', // arrow-right
  left: '\u{e058}', // arrow-left
  lineUp: '\u{e066}', // arrow-line-up
  sun: '\u{e472}', // sun
  moon: '\u{e330}', // moon
  monitor: '\u{e32e}', // monitor
  bell: '\u{e0ce}', // bell
  refresh: '\u{e036}', // arrow-clockwise
  reconnect: '\u{e094}', // arrows-clockwise
  command: '\u{e1c4}', // command
  history: '\u{e1a0}', // clock-counter-clockwise
  clock: '\u{e19a}', // clock
  edit: '\u{e3b4}', // pencil-simple
  copy: '\u{e1ca}', // copy
  external: '\u{e5de}', // arrow-square-out
  share: '\u{e408}', // share-network
  sidebar: '\u{ec24}', // sidebar-simple
  columns: '\u{e546}', // columns
  show: '\u{e220}', // eye
  hide: '\u{e224}', // eye-slash
  passed: '\u{e184}', // check-circle
  failed: '\u{e4f8}', // x-circle
  pending: '\u{e602}', // circle-dashed
  warning: '\u{e4e0}', // warning
  warningCircle: '\u{e4e2}', // warning-circle
  plug: '\u{e946}', // plug
  plugs: '\u{eb5a}', // plugs-connected
  star: '\u{e46a}', // star
  cloud: '\u{e1aa}', // cloud
  server: '\u{e2a0}', // hard-drives
  laptop: '\u{e586}', // laptop
  uploadSimple: '\u{e4c0}', // upload-simple
  downloadSimple: '\u{e20c}', // download-simple
  lock: '\u{e2fa}', // lock
  lockOpen: '\u{e306}', // lock-open
  link: '\u{e2e2}', // link
  lightning: '\u{e2de}', // lightning
  database: '\u{e1de}', // database
  info: '\u{e2ce}', // info
  hourglass: '\u{e2b2}', // hourglass
  shield: '\u{e40c}', // shield-check
  shieldWarning: '\u{e412}', // shield-warning
  key: '\u{e2d6}', // key
  terminal: '\u{eae8}', // terminal-window
  export: '\u{eaf0}', // export
  download: '\u{e20a}', // download
  upload: '\u{e4be}', // upload
  compare: '\u{e0a0}', // arrows-left-right
  globe: '\u{e288}', // globe
  sortAscending: '\u{e444}', // sort-ascending
  sortDescending: '\u{e446}', // sort-descending
  list: '\u{e2f0}', // list
  tray: '\u{e4aa}', // tray
  discard: '\u{e08a}', // arrow-u-up-left
  swap: '\u{e83c}', // swap
  prohibit: '\u{e3de}', // prohibit
} as const;

/** Name of an available icon. */
export type IconName = keyof typeof ICON_GLYPHS;

/** Whether a name read at runtime, from a plugin for instance, is an icon. */
export function isIconName(name: string): name is IconName {
  return Object.hasOwn(ICON_GLYPHS, name);
}

/** Draws an icon of the Phosphor font; it follows the text color. */
@Component({
  selector: 'app-icon',
  template: '{{ glyph() }}',
  host: {
    'aria-hidden': 'true',
    '[class.filled]': 'filled()',
    '[style.font-size.px]': 'size()',
  },
  styles: `
    :host {
      display: inline-flex;
      flex: none;
      align-items: center;
      justify-content: center;
      font-family: 'Phosphor';
      font-style: normal;
      font-weight: normal;
      line-height: 1;
      speak: never;
      -webkit-font-smoothing: antialiased;
    }
    :host(.filled) {
      font-family: 'Phosphor Fill';
    }
  `,
})
export class Icon {
  readonly name = input.required<IconName>();
  readonly size = input(16);
  /** Draws the solid variant, for a mark that is on, such as a star. */
  readonly filled = input(false);
  protected readonly glyph = computed(() => ICON_GLYPHS[this.name()]);
}
