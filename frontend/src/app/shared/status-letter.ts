import { Component, computed, input } from '@angular/core';

const LETTERS: Record<string, string> = {
  modified: 'M',
  added: 'A',
  deleted: 'D',
  renamed: 'R',
  untracked: 'U',
  conflict: '!',
};

/** The status letter of a file: M, A, D, R, U or ! for a conflict. */
@Component({
  selector: 'app-status-letter',
  template: '{{ letter() }}',
  host: {
    '[class]': "'status-letter ' + status()",
    '[attr.title]': 'status()',
  },
})
export class StatusLetter {
  readonly status = input.required<string>();
  protected readonly letter = computed(() => LETTERS[this.status()] ?? '?');
}
