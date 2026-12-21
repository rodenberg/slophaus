import { Component, inject, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import type { Prompt, PromptRequestedEvent } from '@backend/domain';
import { Service as PromptsService } from '@backend/features/prompts';
import { inDesktopHost } from '@core/runtime/desktop-host';
import { onRuntimeEvent } from '@core/runtime/runtime-events';
import { OperationsStore } from '@core/operations/operations-store';
import { DialogFrame } from '@shared/dialog-frame';

const TITLES: Record<string, string> = {
  username: 'Sign in',
  password: 'Password or token',
  passphrase: 'Key passphrase',
  hostKey: 'Unknown host',
  confirm: 'Confirm',
};

/**
 * Shows the questions Git and SSH ask (username, password, passphrase, host
 * key) over whatever is open, and sends the answer back (F-AUTH). Git's own
 * credential helper keeps a password after a successful sign-in.
 */
@Component({
  selector: 'app-credential-prompt',
  imports: [DialogFrame, FormsModule],
  template: `
    @if (prompts()[0]; as prompt) {
      <app-dialog-frame
        [title]="title(prompt)"
        [subtitle]="prompt.host ? 'For ' + prompt.host : ''"
        [width]="460"
        (closed)="cancel(prompt)"
      >
        @if (prompt.kind === 'hostKey') {
          <p class="question">{{ prompt.question }}</p>
          <p class="hint">Trust it only if the fingerprint matches what the host publishes.</p>
        } @else {
          <label class="field">
            <span class="field-label">{{
              prompt.kind === 'username'
                ? 'Username'
                : prompt.kind === 'passphrase'
                  ? 'Passphrase for ' + prompt.host
                  : prompt.username
                    ? 'Password or token for ' + prompt.username
                    : 'Password or token'
            }}</span>
            <input
              class="text-input"
              [type]="prompt.secret ? 'password' : 'text'"
              [(ngModel)]="value"
              (keydown.enter)="answer(prompt)"
              autofocus
            />
          </label>
        }
        <ng-container dialog-footer>
          <span class="footer-note">Git asked this question.</span>
          <button type="button" class="button" (click)="cancel(prompt)">
            {{ prompt.kind === 'hostKey' ? 'Do not connect' : 'Cancel' }}
          </button>
          <button type="button" class="button primary" (click)="answer(prompt)">
            {{ prompt.kind === 'hostKey' ? 'Trust and connect' : 'Continue' }}
          </button>
        </ng-container>
      </app-dialog-frame>
    }
  `,
  styles: `
    .question {
      margin: 0;
      font-family: var(--font-mono);
      font-size: var(--text-sm);
      white-space: pre-wrap;
      user-select: text;
    }
    .hint {
      margin: 0;
      color: var(--color-text-muted);
    }
  `,
})
export class CredentialPrompt {
  private readonly operations = inject(OperationsStore);
  protected readonly prompts = signal<Prompt[]>([]);
  protected value = '';

  constructor() {
    if (!inDesktopHost()) {
      return;
    }
    void PromptsService.Pending().then((pending) => this.prompts.set(pending ?? []));
    onRuntimeEvent<PromptRequestedEvent>('prompt:requested', (event) => {
      this.prompts.update((prompts) => [...prompts, event.prompt]);
    });
    onRuntimeEvent<{ promptId: string }>('prompt:closed', (event) => {
      this.prompts.update((prompts) => prompts.filter((prompt) => prompt.id !== event.promptId));
    });
  }

  protected title(prompt: Prompt): string {
    return TITLES[prompt.kind] ?? 'Git asks';
  }

  protected answer(prompt: Prompt): void {
    const value = prompt.kind === 'hostKey' ? 'yes' : this.value;
    this.value = '';
    void this.operations.run('Answer', () =>
      PromptsService.Answer(prompt.id, {
        value,
        cancelled: false,
        remember: true,
      }),
    );
  }

  protected cancel(prompt: Prompt): void {
    this.value = '';
    if (prompt.kind === 'hostKey') {
      void PromptsService.Answer(prompt.id, {
        value: 'no',
        cancelled: false,
        remember: false,
      });
      return;
    }
    void PromptsService.Cancel(prompt.id);
  }
}
