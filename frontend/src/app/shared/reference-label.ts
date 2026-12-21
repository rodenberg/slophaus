import { Component, computed, input } from '@angular/core';
import { Icon, type IconName } from './icon';

/** How a label reads: the current branch, a local or remote branch, a tag. */
export type LabelKind = 'current' | 'local' | 'remote' | 'tag' | 'stash';

const ICONS: Record<LabelKind, IconName> = {
  current: 'passed',
  local: 'branch',
  remote: 'cloud',
  tag: 'tag',
  stash: 'stash',
};

/** A reference label on a commit row (section 7.6). */
@Component({
  selector: 'app-reference-label',
  imports: [Icon],
  template: `<app-icon [name]="icon()" [size]="11" />{{ name() }}`,
  host: { '[class]': 'kind()', '[attr.title]': 'name()' },
  styles: `
    :host {
      display: inline-flex;
      flex: none;
      align-items: center;
      gap: 3px;
      max-width: 220px;
      height: 18px;
      padding: 0 6px;
      overflow: hidden;
      border: 1px solid currentColor;
      border-radius: var(--radius-sm);
      font-family: var(--font-mono);
      font-size: 11px;
      font-weight: 600;
      white-space: nowrap;
      text-overflow: ellipsis;
    }
    :host(.current) {
      color: var(--label-current);
      background: color-mix(in srgb, var(--label-current) 14%, transparent);
    }
    :host(.local) {
      color: var(--label-local);
      background: color-mix(in srgb, var(--label-local) 12%, transparent);
    }
    :host(.remote) {
      color: var(--label-remote);
      background: color-mix(in srgb, var(--label-remote) 12%, transparent);
    }
    :host(.tag) {
      color: var(--label-tag);
      background: color-mix(in srgb, var(--label-tag) 12%, transparent);
    }
    :host(.stash) {
      color: var(--color-text-muted);
    }
  `,
})
export class ReferenceLabel {
  readonly name = input.required<string>();
  readonly kind = input.required<LabelKind>();
  protected readonly icon = computed(() => ICONS[this.kind()]);
}
