import { Component, computed, input } from '@angular/core';

/**
 * Code points of the Phosphor icon font, bundled with the application. The
 * comment gives the Phosphor name of each icon.
 */
const ICON_GLYPHS = {
  plus: '\u{e3d4}', // plus
  minus: '\u{e32a}', // minus
  close: '\u{e4f6}', // x
  trash: '\u{e4a6}', // trash
  chevronRight: '\u{e13a}', // caret-right
  chevronDown: '\u{e136}', // caret-down
  chevronLeft: '\u{e138}', // caret-left
  back: '\u{e058}', // arrow-left
  chevronUp: '\u{e13c}', // caret-up
  more: '\u{e1fe}', // dots-three
  terminal: '\u{eae8}', // terminal-window
  branch: '\u{e278}', // git-branch
  file: '\u{e230}', // file
  folder: '\u{e24a}', // folder
  folderOpen: '\u{e256}', // folder-open
  folderPlus: '\u{e258}', // folder-plus
  settings: '\u{e272}', // gear-six
  search: '\u{e30c}', // magnifying-glass
  filter: '\u{e268}', // funnel-simple
  check: '\u{e182}', // check
  verified: '\u{e606}', // seal-check
  push: '\u{e08e}', // arrow-up
  pull: '\u{e03e}', // arrow-down
  discard: '\u{e08a}', // arrow-u-up-left
  sun: '\u{e472}', // sun
  moon: '\u{e330}', // moon
  bell: '\u{e0ce}', // bell
  refresh: '\u{e036}', // arrow-clockwise
  command: '\u{e1c4}', // command
  history: '\u{e1a0}', // clock-counter-clockwise
  clock: '\u{e19a}', // clock
  diff: '\u{e27c}', // git-diff
  edit: '\u{e3b4}', // pencil-simple
  copy: '\u{e1ca}', // copy
  external: '\u{e5de}', // arrow-square-out
  sidebar: '\u{ec24}', // sidebar-simple
  treeView: '\u{ee48}', // tree-view
  listView: '\u{e2f0}', // list
  pin: '\u{e3e2}', // push-pin
  show: '\u{e220}', // eye
  hide: '\u{e224}', // eye-slash
  merge: '\u{e280}', // git-merge
  fork: '\u{e27e}', // git-fork
  pullRequest: '\u{e282}', // git-pull-request
  commit: '\u{e27a}', // git-commit
  passed: '\u{e184}', // check-circle
  failed: '\u{e4f8}', // x-circle
  pending: '\u{e602}', // circle-dashed
  warning: '\u{e4e2}', // warning-circle
  user: '\u{e4c2}', // user
  tag: '\u{e478}', // tag
  stash: '\u{e00e}', // archive-box
  cloud: '\u{e1aa}', // cloud
  cloudDown: '\u{e1ac}', // cloud-arrow-down
  cloudUp: '\u{e1ae}', // cloud-arrow-up
  globe: '\u{e288}', // globe
  database: '\u{e1de}', // database
  fetch: '\u{e094}', // arrows-clockwise
  gitFlow: '\u{e6ec}', // flow-arrow
  toolbox: '\u{eca0}', // toolbox
  finder: '\u{e25a}', // folder-simple
  undo: '\u{e038}', // arrow-counter-clockwise
  list: '\u{eadc}', // list-checks
  grid: '\u{e464}', // squares-four
  cube: '\u{e1da}', // cube
  tree: '\u{e67c}', // tree-structure
  info: '\u{e2ce}', // info
  lock: '\u{e2fa}', // lock
  unlock: '\u{e306}', // lock-open
  key: '\u{e2d6}', // key
  shield: '\u{e40c}', // shield-check
  play: '\u{e3d0}', // play
  stop: '\u{e46c}', // stop
  pause: '\u{e39e}', // pause
  skip: '\u{e5a6}', // skip-forward
  rewind: '\u{e6a8}', // rewind
  cherry: '\u{e830}', // cherries
  arrowLeft: '\u{e058}', // arrow-left
  arrowRight: '\u{e06c}', // arrow-right
  swap: '\u{e0a0}', // arrows-left-right
  columns: '\u{e546}', // columns
  rows: '\u{e5a2}', // rows
  dotsVertical: '\u{eae2}', // dots-six-vertical
  archive: '\u{e00c}', // archive
  patch: '\u{e0b2}', // bandaids
  blame: '\u{e73c}', // user-list
  link: '\u{e2e2}', // link
  star: '\u{e46a}', // star
  export: '\u{eaf0}', // export
  download: '\u{e20c}', // download-simple
  upload: '\u{e4c0}', // upload-simple
  plug: '\u{e946}', // plug
  lightning: '\u{e2de}', // lightning
  spinner: '\u{e66c}', // spinner-gap
  question: '\u{e3e8}', // question
  sparkle: '\u{e6a2}', // sparkle
  eraser: '\u{e21e}', // eraser
  circle: '\u{e18a}', // circle
  dot: '\u{ece0}', // dot-outline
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
  host: { 'aria-hidden': 'true', '[style.font-size.px]': 'size()' },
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
  `,
})
export class Icon {
  readonly name = input.required<IconName>();
  readonly size = input(16);
  protected readonly glyph = computed(() => ICON_GLYPHS[this.name()]);
}
