import { Component, input, signal } from '@angular/core';
import type { Report } from '@backend/features/secretscan';
import { Icon } from '@shared/icon';

/**
 * The warning under the commit message when the staged changes hold what
 * looks like a key, token, password or key file. The secrets are masked.
 */
@Component({
  selector: 'app-secret-warning',
  imports: [Icon],
  template: `
    @if (report(); as report) {
      <div class="warning" role="alert">
        <button type="button" class="summary" (click)="open.set(!open())">
          <app-icon name="warning" [size]="15" />
          <span class="title">
            {{ report.findings?.length }} possible
            {{ report.findings?.length === 1 ? 'secret' : 'secrets' }} in the staged changes
          </span>
          <span class="toggle">{{ open() ? 'Hide' : 'Show' }}</span>
        </button>
        @if (open()) {
          <ul>
            @for (finding of report.findings; track $index) {
              <li>
                <span class="where"
                  >{{ finding.path }}{{ finding.line ? ':' + finding.line : '' }}</span
                >
                <span class="rule">{{ finding.rule }}</span>
                <code>{{ finding.excerpt }}</code>
              </li>
            }
          </ul>
          <p class="hint">
            Unstage the file, or move the value to an environment variable or a secrets manager. If
            a value is meant to be there (a test key, an example), add
            <code>slophaus:allow-secret</code> in a comment on that line.
            @if (report.partial) {
              The staged changes are large, so only part of them was checked.
            }
          </p>
        }
      </div>
    }
  `,
  styles: `
    .warning {
      border: 1px solid color-mix(in srgb, var(--color-warning) 55%, transparent);
      border-radius: var(--radius-md);
      background: color-mix(in srgb, var(--color-warning) 12%, var(--color-background));
    }
    .summary {
      display: flex;
      align-items: center;
      gap: 8px;
      width: 100%;
      padding: 6px 10px;
      border: none;
      background: none;
      color: var(--color-warning);
      text-align: left;
      cursor: pointer;
    }
    .title {
      flex: 1;
      color: var(--color-text-strong);
      font-weight: 500;
    }
    .toggle {
      font-size: var(--text-sm);
    }
    ul {
      display: flex;
      flex-direction: column;
      gap: 4px;
      max-height: 140px;
      margin: 0;
      padding: 0 10px 6px;
      overflow-y: auto;
      list-style: none;
    }
    li {
      display: flex;
      align-items: baseline;
      gap: 8px;
      min-width: 0;
      font-size: var(--text-sm);
    }
    .where {
      flex: none;
      color: var(--color-text-strong);
      font-family: var(--font-mono);
    }
    .rule {
      flex: none;
      color: var(--color-warning);
    }
    code {
      overflow: hidden;
      color: var(--color-text-muted);
      font-family: var(--font-mono);
      text-overflow: ellipsis;
      white-space: nowrap;
    }
    .hint {
      margin: 0;
      padding: 0 10px 8px;
      color: var(--color-text-muted);
      font-size: var(--text-sm);
    }
    .hint code {
      color: var(--color-text);
    }
  `,
})
export class SecretWarning {
  readonly report = input<Report | undefined>();
  protected readonly open = signal(false);
}
