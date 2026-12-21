import { Component, inject, output } from '@angular/core';
import { OperationsStore, type Notice } from '@core/operations/operations-store';
import { ago } from '@shared/format';
import { Icon } from '@shared/icon';

/** The bell's list: the last 50 notices (section 6.35). */
@Component({
  selector: 'app-notice-list',
  imports: [Icon],
  host: { '(document:keydown.escape)': 'closed.emit()' },
  template: `
    <div class="catcher" (click)="closed.emit()"></div>
    <div class="panel">
      <div class="section-title">Notifications</div>
      @for (notice of operations.notices(); track notice.id) {
        <div class="notice">
          <app-icon
            [name]="
              notice.tone === 'error' ? 'warning' : notice.tone === 'success' ? 'passed' : 'info'
            "
            [class]="notice.tone"
          />
          <div class="text">
            <strong
              >{{ notice.title }}
              @if (notice.count > 1) {
                <span class="count">×{{ notice.count }}</span>
              }
            </strong>
            <span>{{ notice.message }}</span>
            @if (notice.details) {
              <button type="button" class="link" (click)="showDetails(notice)">Details</button>
            }
          </div>
          <span class="time">{{ ago(notice.at / 1000) }}</span>
        </div>
      } @empty {
        <div class="empty">Nothing yet.</div>
      }
    </div>
  `,
  styles: `
    .catcher {
      position: fixed;
      inset: 0;
      z-index: 200;
    }
    .panel {
      position: absolute;
      top: 44px;
      right: 12px;
      z-index: 201;
      display: flex;
      flex-direction: column;
      gap: 6px;
      width: 380px;
      max-height: 480px;
      padding: 12px;
      overflow: auto;
      border: 1px solid var(--color-border);
      border-radius: var(--radius-lg);
      background: var(--color-surface-raised);
      box-shadow: var(--shadow-overlay);
      --wails-draggable: no-drag;
    }
    .notice {
      display: flex;
      gap: 8px;
      padding: 6px 0;
      border-bottom: 1px solid var(--color-border);
    }
    .text {
      display: flex;
      flex: 1;
      flex-direction: column;
      color: var(--color-text-muted);
      word-break: break-word;
      user-select: text;
    }
    .text strong {
      color: var(--color-text-strong);
    }
    .count {
      margin-left: 4px;
      color: var(--color-text-subtle);
      font-weight: normal;
    }
    .link {
      align-self: flex-start;
      padding: 0;
      border: none;
      background: none;
      color: var(--color-accent);
      cursor: pointer;
      font: inherit;
    }
    .time {
      color: var(--color-text-subtle);
      font-size: var(--text-xs);
      white-space: nowrap;
    }
    .error {
      color: var(--color-danger);
    }
    .success {
      color: var(--color-success);
    }
    .info {
      color: var(--color-info);
    }
    .empty {
      color: var(--color-text-subtle);
    }
  `,
})
export class NoticeList {
  readonly closed = output<void>();
  protected readonly operations = inject(OperationsStore);
  protected readonly ago = ago;

  protected showDetails(notice: Notice): void {
    this.closed.emit();
    this.operations.showDetails(notice);
  }
}
