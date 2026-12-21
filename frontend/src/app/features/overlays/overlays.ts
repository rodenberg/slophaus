import { Component, inject } from '@angular/core';
import { DialogStore } from '@core/dialogs/dialog-store';
import { OperationsStore } from '@core/operations/operations-store';
import { ContextMenu } from './context-menu';
import { CredentialPrompt } from './credential-prompt';
import { FailureDetails } from './failure-details';
import { TextQuestionDialog } from './text-question';
import { DialogFrame } from '@shared/dialog-frame';
import { Icon } from '@shared/icon';

/** Toasts, the context menu, confirmations, text questions and Git's
 * credential prompts, over everything else. */
@Component({
  selector: 'app-overlays',
  imports: [ContextMenu, CredentialPrompt, FailureDetails, TextQuestionDialog, DialogFrame, Icon],
  template: `
    <app-context-menu />
    <app-credential-prompt />
    <app-failure-details />
    @if (dialogs.question()) {
      <app-text-question />
    }
    @if (dialogs.confirmation(); as confirmation) {
      <app-dialog-frame [title]="confirmation.title" (closed)="confirmation.resolve(false)">
        <p class="message">{{ confirmation.message }}</p>
        @if (confirmation.details?.length) {
          <div class="details">
            @for (detail of confirmation.details; track $index) {
              <code>{{ detail }}</code>
            }
          </div>
        }
        <ng-container dialog-footer>
          <button type="button" class="button" (click)="confirmation.resolve(false)">Cancel</button>
          <button
            type="button"
            class="button"
            [class.danger]="confirmation.danger"
            [class.primary]="!confirmation.danger"
            (click)="confirmation.resolve(true)"
            autofocus
          >
            {{ confirmation.confirm }}
          </button>
        </ng-container>
      </app-dialog-frame>
    }
    <div class="toasts">
      @for (toast of operations.toasts(); track toast.id) {
        <div class="toast" [class]="toast.tone">
          <app-icon
            [name]="
              toast.tone === 'error' ? 'warning' : toast.tone === 'success' ? 'passed' : 'info'
            "
            [size]="18"
          />
          <div class="text">
            <strong
              >{{ toast.title }}
              @if (toast.count > 1) {
                <span class="count">×{{ toast.count }}</span>
              }
            </strong>
            <span>{{ toast.message }}</span>
            @if (toast.details) {
              <button type="button" class="link" (click)="operations.showDetails(toast)">
                Details
              </button>
            }
          </div>
          @if (toast.action; as action) {
            <button
              type="button"
              class="button small"
              (click)="action.run(); operations.dismiss(toast.id)"
            >
              {{ action.label }}
            </button>
          }
          <button type="button" class="close" (click)="operations.dismiss(toast.id)">
            <app-icon name="close" [size]="12" />
          </button>
        </div>
      }
    </div>
  `,
  styles: `
    .message {
      margin: 0;
      white-space: pre-wrap;
    }
    .details {
      display: flex;
      flex-direction: column;
      gap: 4px;
      max-height: 240px;
      padding: 8px 10px;
      overflow: auto;
      border-radius: var(--radius-md);
      background: var(--color-field);
    }
    code {
      font-family: var(--font-mono);
      font-size: var(--text-sm);
      user-select: text;
    }
    .toasts {
      position: fixed;
      right: 16px;
      bottom: 44px;
      z-index: 300;
      display: flex;
      flex-direction: column;
      gap: 8px;
      width: 380px;
    }
    .toast {
      display: flex;
      align-items: flex-start;
      gap: 10px;
      padding: 10px 12px;
      border: 1px solid var(--color-border);
      border-radius: var(--radius-lg);
      background: var(--color-surface-raised);
      box-shadow: var(--shadow-overlay);
      animation: rise var(--duration-fast) ease-out;
    }
    .toast.error app-icon {
      color: var(--color-danger);
    }
    .toast.success app-icon {
      color: var(--color-success);
    }
    .toast.info app-icon {
      color: var(--color-info);
    }
    .text {
      display: flex;
      flex: 1;
      flex-direction: column;
      gap: 2px;
      min-width: 0;
      color: var(--color-text-muted);
      white-space: pre-wrap;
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
      margin-top: 2px;
      padding: 0;
      border: none;
      background: none;
      color: var(--color-accent);
      cursor: pointer;
      font: inherit;
    }
    .close {
      border: none;
      background: none;
      color: var(--color-text-subtle);
      cursor: pointer;
    }
    @keyframes rise {
      from {
        opacity: 0;
        transform: translateY(6px);
      }
    }
  `,
})
export class Overlays {
  protected readonly dialogs = inject(DialogStore);
  protected readonly operations = inject(OperationsStore);
}
