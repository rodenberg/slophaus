import { Component, computed, inject, signal } from '@angular/core';
import { Service as EditorsService } from '@backend/features/editors';
import { OperationsStore } from '@core/operations/operations-store';
import { DialogFrame } from '@shared/dialog-frame';

interface Piece {
  text: string;
  address?: string;
}

const ADDRESS = /https?:\/\/[^\s'"<>)]+/g;

/**
 * The full output behind a failed operation: the plain message on top, then
 * what git and the server printed, with addresses clickable (a host's "allow
 * this secret" link, for example) and a Copy button.
 */
@Component({
  selector: 'app-failure-details',
  imports: [DialogFrame],
  template: `
    @if (operations.detailsShown(); as notice) {
      <app-dialog-frame [title]="notice.title + ' failed'" [width]="680" (closed)="close()">
        <p class="message">{{ notice.message }}</p>
        <div class="output">
          @for (line of lines(); track $index) {
            <div class="line">
              @for (piece of line; track $index) {
                @if (piece.address) {
                  <a href="#" (click)="open($event, piece.address)">{{ piece.text }}</a>
                } @else {
                  <span>{{ piece.text }}</span>
                }
              }
            </div>
          }
        </div>
        <ng-container dialog-footer>
          <span class="footer-note">{{ copied() ? 'Copied.' : '' }}</span>
          <button type="button" class="button" (click)="copy()">Copy output</button>
          <button type="button" class="button primary" (click)="close()" autofocus>Close</button>
        </ng-container>
      </app-dialog-frame>
    }
  `,
  styles: `
    .message {
      margin: 0 0 10px;
      white-space: pre-wrap;
      user-select: text;
    }
    .output {
      max-height: 360px;
      margin: 0;
      padding: 10px 12px;
      overflow: auto;
      border-radius: var(--radius-md);
      background: var(--color-field);
      font-family: var(--font-mono);
      font-size: var(--text-sm);
      line-height: 1.45;
      user-select: text;
    }
    .line {
      min-height: 1.45em;
      white-space: pre-wrap;
      word-break: break-word;
    }
    a {
      color: var(--color-accent);
    }
    .footer-note {
      margin-right: auto;
      color: var(--color-text-subtle);
    }
  `,
})
export class FailureDetails {
  protected readonly operations = inject(OperationsStore);
  protected readonly copied = signal(false);

  protected readonly lines = computed<Piece[][]>(() =>
    (this.operations.detailsShown()?.details ?? '').split('\n').map(splitAddresses),
  );

  protected open(event: Event, address: string): void {
    event.preventDefault();
    void EditorsService.OpenAddress(address);
  }

  protected async copy(): Promise<void> {
    const notice = this.operations.detailsShown();
    if (!notice) return;
    await navigator.clipboard.writeText(`${notice.message}\n\n${notice.details ?? ''}`);
    this.copied.set(true);
  }

  protected close(): void {
    this.copied.set(false);
    this.operations.detailsShown.set(undefined);
  }
}

function splitAddresses(line: string): Piece[] {
  const pieces: Piece[] = [];
  let last = 0;
  for (const match of line.matchAll(ADDRESS)) {
    const start = match.index ?? 0;
    if (start > last) pieces.push({ text: line.slice(last, start) });
    pieces.push({ text: match[0], address: match[0] });
    last = start + match[0].length;
  }
  if (last < line.length || pieces.length === 0) pieces.push({ text: line.slice(last) });
  return pieces;
}
