import { Component, input } from '@angular/core';
import { onMacOS } from '@core/runtime/desktop-host';
import { Icon } from './icon';

/** The slophaus mark and name, as the title bar shows them. */
@Component({
  selector: 'app-brand',
  imports: [Icon],
  host: { '[class.inset]': 'inset() && macOS' },
  template: `
    <app-icon name="branch" [size]="18" class="mark" />
    <span>slop<b>haus</b></span>
  `,
  styles: `
    :host {
      display: flex;
      align-items: center;
      gap: 8px;
      color: var(--color-text-strong);
      font-size: var(--text-lg);
      font-weight: 500;
      /* Wails does not drag by inline text, so presses go to the bar behind. */
      pointer-events: none;
    }
    /* Leaves room for the macOS window buttons. */
    :host(.inset) {
      padding-left: 72px;
    }
    b {
      color: var(--color-accent);
      font-weight: 600;
    }
    .mark {
      color: var(--color-accent);
    }
  `,
})
export class Brand {
  /** Whether to leave room for the window buttons on macOS. */
  readonly inset = input(true);
  protected readonly macOS = onMacOS();
}
