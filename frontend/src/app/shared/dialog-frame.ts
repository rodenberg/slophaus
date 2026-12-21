import { Component, input, output } from '@angular/core';
import { IconButton } from './icon-button';

/**
 * A modal panel over a dimmed backdrop: title, one line of explanation,
 * body, and a footer with a muted note on the left and the buttons on the
 * right (section 7.25). Escape and the close button close it; a click on
 * the backdrop does not, so a stray click loses nothing.
 */
@Component({
  selector: 'app-dialog-frame',
  imports: [IconButton],
  host: { '(document:keydown.escape)': 'closeOnEscape($event)' },
  template: `
    <div class="backdrop"></div>
    <div class="window-handle"></div>
    <section
      class="panel"
      role="dialog"
      aria-modal="true"
      [attr.aria-label]="title()"
      [style.width.px]="width()"
    >
      <header>
        <h2>{{ title() }}</h2>
        <app-icon-button icon="close" label="Close" (pressed)="closed.emit()" />
      </header>
      @if (subtitle()) {
        <p class="subtitle">{{ subtitle() }}</p>
      }
      <div class="content"><ng-content /></div>
      <footer><ng-content select="[dialog-footer]" /></footer>
    </section>
  `,
  styleUrl: './dialog-frame.css',
})
export class DialogFrame {
  readonly title = input.required<string>();
  readonly subtitle = input('');
  readonly width = input(520);
  readonly closed = output<void>();

  /** Escape already handled, by a menu over the dialog, leaves it open. */
  protected closeOnEscape(event: Event): void {
    if (!event.defaultPrevented) {
      this.closed.emit();
    }
  }
}
