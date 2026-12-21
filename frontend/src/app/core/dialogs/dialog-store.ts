import { Injectable, signal } from '@angular/core';

/** The dialogs of section 7.25, by name. */
export type DialogKind =
  | 'clone'
  | 'createRepository'
  | 'scanFolder'
  | 'newBranch'
  | 'deleteBranch'
  | 'renameBranch'
  | 'checkout'
  | 'merge'
  | 'rebase'
  | 'interactiveRebase'
  | 'pick'
  | 'reset'
  | 'tag'
  | 'stash'
  | 'discard'
  | 'fetch'
  | 'pull'
  | 'push'
  | 'gitFlow'
  | 'addRemote'
  | 'addWorktree'
  | 'patch'
  | 'actionOutput'
  | 'repositorySettings';

/** An open dialog with what it was opened for. */
export interface OpenDialog {
  kind: DialogKind;
  repositoryId: string;
  data: Record<string, unknown>;
}

/** A question with Cancel and a confirming button. */
export interface Confirmation {
  title: string;
  message: string;
  details?: string[];
  confirm: string;
  danger?: boolean;
  resolve: (confirmed: boolean) => void;
}

/** A question that wants a line of text. */
export interface TextQuestion {
  title: string;
  label: string;
  value: string;
  confirm: string;
  resolve: (value: string | undefined) => void;
}

/** Opens one dialog at a time, and the confirmation and text questions. */
@Injectable({ providedIn: 'root' })
export class DialogStore {
  readonly open = signal<OpenDialog | undefined>(undefined);
  readonly confirmation = signal<Confirmation | undefined>(undefined);
  readonly question = signal<TextQuestion | undefined>(undefined);

  show(kind: DialogKind, repositoryId = '', data: Record<string, unknown> = {}): void {
    this.open.set({ kind, repositoryId, data });
  }

  close(): void {
    this.open.set(undefined);
  }

  confirm(options: Omit<Confirmation, 'resolve'>): Promise<boolean> {
    return new Promise((resolve) => {
      this.confirmation.set({
        ...options,
        resolve: (confirmed) => {
          this.confirmation.set(undefined);
          resolve(confirmed);
        },
      });
    });
  }

  ask(options: Omit<TextQuestion, 'resolve'>): Promise<string | undefined> {
    return new Promise((resolve) => {
      this.question.set({
        ...options,
        resolve: (value) => {
          this.question.set(undefined);
          resolve(value);
        },
      });
    });
  }
}
