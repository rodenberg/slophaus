import { Component, input } from '@angular/core';
import type { PlannedCommand } from '@backend/domain';

/**
 * The "What will run" box: the git commands an action plans, the
 * destructive ones marked (section 6.20). The same component serves every
 * dialog, so the preview and the run come from the same backend code.
 */
@Component({
  selector: 'app-command-preview',
  template: `
    <div class="preview">
      <div class="section-title">What will run</div>
      @for (command of commands(); track $index) {
        <div class="command" [class.destructive]="command.destructive">
          <code>git {{ command.arguments?.join(' ') }}</code>
          @if (command.note) {
            <span class="note">{{ command.note }}</span>
          }
        </div>
      } @empty {
        <div class="note">Nothing to run.</div>
      }
    </div>
  `,
  styles: `
    .preview {
      display: flex;
      flex-direction: column;
      gap: 6px;
      padding: 10px 12px;
      border: 1px solid var(--color-border);
      border-radius: var(--radius-md);
      background: var(--color-field);
    }
    .command {
      display: flex;
      flex-direction: column;
      gap: 2px;
    }
    code {
      font-family: var(--font-mono);
      font-size: var(--text-sm);
      color: var(--color-text-strong);
      word-break: break-all;
      user-select: text;
    }
    .destructive code {
      color: var(--color-danger);
    }
    .note {
      color: var(--color-text-subtle);
      font-size: var(--text-xs);
    }
  `,
})
export class CommandPreview {
  readonly commands = input<PlannedCommand[] | null | undefined>([]);
}
