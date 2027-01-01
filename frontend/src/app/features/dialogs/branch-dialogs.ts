import { Component, computed, inject, input, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { Service as ReferencesService } from '@backend/features/references';
import { RepositoryActions } from '@core/commands/repository-actions';
import { DialogStore, type OpenDialog } from '@core/dialogs/dialog-store';
import { OperationsStore } from '@core/operations/operations-store';
import { SessionsStore } from '@core/workspace/sessions-store';
import { CommandPreview } from '@shared/command-preview';
import { DialogFrame } from '@shared/dialog-frame';
import { plannedCommands } from './planned';

/** New branch: name with the folder prefixes in use, start point, check out,
 * track (section 7.25). */
@Component({
  selector: 'app-new-branch-dialog',
  imports: [DialogFrame, FormsModule, CommandPreview],
  template: `
    <app-dialog-frame
      title="New branch"
      [subtitle]="'From ' + (startPoint() || 'the current commit')"
      (closed)="dialogs.close()"
    >
      <label class="field">
        <span class="field-label">Name</span>
        <input
          class="text-input"
          [ngModel]="name()"
          (ngModelChange)="name.set($event)"
          (keydown.enter)="create()"
          autofocus
        />
        <span class="prefixes">
          @for (prefix of prefixes(); track prefix) {
            <button
              type="button"
              class="badge"
              (click)="name.set(prefix + name().replace(prefix, ''))"
            >
              {{ prefix }}
            </button>
          }
        </span>
      </label>
      <label class="field">
        <span class="field-label">Start point</span>
        <input
          class="text-input"
          placeholder="HEAD"
          [ngModel]="startPoint()"
          (ngModelChange)="startPoint.set($event)"
        />
      </label>
      <div class="checks">
        <label
          ><input
            type="checkbox"
            class="checkbox"
            [ngModel]="checkout()"
            (ngModelChange)="checkout.set($event)"
          />
          Check out the new branch</label
        >
        <label
          ><input
            type="checkbox"
            class="checkbox"
            [ngModel]="track()"
            (ngModelChange)="track.set($event)"
          />
          Track the start point</label
        >
      </div>
      <app-command-preview [commands]="plan.commands()" />
      <ng-container dialog-footer>
        <span class="footer-note">{{ plan.problem() }}</span>
        <button type="button" class="button" (click)="dialogs.close()">Cancel</button>
        <button
          type="button"
          class="button primary"
          [disabled]="!name().trim() || !!plan.problem()"
          (click)="create()"
        >
          Create branch
        </button>
      </ng-container>
    </app-dialog-frame>
  `,
  styles: `
    .prefixes {
      display: flex;
      gap: 4px;
      flex-wrap: wrap;
    }
    .prefixes .badge {
      border: 1px solid var(--color-border);
      background: transparent;
      color: var(--color-text-muted);
      cursor: pointer;
    }
    .checks {
      display: flex;
      gap: 18px;
    }
    .checks label {
      display: flex;
      align-items: center;
      gap: 6px;
    }
  `,
})
export class NewBranchDialog {
  readonly dialog = input.required<OpenDialog>();
  protected readonly dialogs = inject(DialogStore);
  private readonly operations = inject(OperationsStore);
  private readonly sessions = inject(SessionsStore);
  protected readonly name = signal('');
  protected readonly startPoint = signal('');
  protected readonly checkout = signal(true);
  protected readonly track = signal(false);

  protected readonly prefixes = computed(() => {
    const names = (this.sessions.session(this.dialog().repositoryId).references().references ?? [])
      .filter((reference) => reference.kind === 'local')
      .map((reference) => reference.name);
    return [
      ...new Set(
        names
          .filter((name) => name.includes('/'))
          .map((name) => name.slice(0, name.indexOf('/') + 1)),
      ),
    ];
  });

  protected readonly plan = plannedCommands(() =>
    this.name().trim()
      ? ReferencesService.CreateBranch(this.dialog().repositoryId, this.options(), true)
      : undefined,
  );

  constructor() {
    queueMicrotask(() => {
      this.startPoint.set(String(this.dialog().data['startPoint'] ?? ''));
      this.track.set(!!this.dialog().data['track']);
    });
  }

  private options() {
    return {
      name: this.name().trim(),
      startPoint: this.startPoint().trim(),
      checkout: this.checkout(),
      track: this.track(),
    };
  }

  protected async create(): Promise<void> {
    if (!this.name().trim()) return;
    const outcome = await this.operations.runOutcome('Create branch', () =>
      ReferencesService.CreateBranch(this.dialog().repositoryId, this.options(), false),
    );
    if (outcome) this.dialogs.close();
  }
}

/** Delete a branch locally, on its remote, or both; an unmerged branch names
 * the commits that would become unreachable. */
@Component({
  selector: 'app-delete-branch-dialog',
  imports: [DialogFrame, FormsModule],
  template: `
    <app-dialog-frame [title]="'Delete ' + name()" (closed)="dialogs.close()">
      @if (!remoteOnly()) {
        <label class="check"
          ><input type="checkbox" class="checkbox" [(ngModel)]="local" /> Delete the local
          branch</label
        >
      }
      @if (upstream() || remoteOnly()) {
        <label class="check"
          ><input type="checkbox" class="checkbox" [(ngModel)]="remote" /> Delete
          {{ upstream() || name() }} on the remote</label
        >
      }
      @if (unmerged().length) {
        <div class="warning">
          <strong>These commits are on no other branch and would become unreachable:</strong>
          @for (commit of unmerged(); track commit) {
            <code>{{ commit }}</code>
          }
          <label class="check"
            ><input type="checkbox" class="checkbox" [(ngModel)]="force" /> Delete anyway (the hash
            is kept for the safety period)</label
          >
        </div>
      }
      <ng-container dialog-footer>
        <button type="button" class="button" (click)="dialogs.close()">Cancel</button>
        <button
          type="button"
          class="button danger"
          [disabled]="(unmerged().length && !force && local) || (!local && !remote)"
          (click)="delete()"
        >
          Delete
        </button>
      </ng-container>
    </app-dialog-frame>
  `,
  styles: `
    .check {
      display: flex;
      align-items: center;
      gap: 8px;
    }
    .warning {
      display: flex;
      flex-direction: column;
      gap: 4px;
      padding: 10px;
      border-radius: var(--radius-md);
      background: color-mix(in srgb, var(--color-warning) 12%, transparent);
    }
    code {
      font-family: var(--font-mono);
      font-size: var(--text-sm);
    }
  `,
})
export class DeleteBranchDialog {
  readonly dialog = input.required<OpenDialog>();
  protected readonly dialogs = inject(DialogStore);
  private readonly operations = inject(OperationsStore);
  private readonly actions = inject(RepositoryActions);
  protected readonly name = computed(() => String(this.dialog().data['name'] ?? ''));
  protected readonly upstream = computed(() => String(this.dialog().data['upstream'] ?? ''));
  protected readonly remoteOnly = computed(() => !!this.dialog().data['remoteOnly']);
  protected readonly unmerged = signal<string[]>([]);
  protected local = true;
  protected remote = false;
  protected force = false;

  constructor() {
    queueMicrotask(() => {
      if (this.remoteOnly()) {
        this.local = false;
        this.remote = true;
        return;
      }
      void ReferencesService.UnmergedCommits(this.dialog().repositoryId, this.name()).then(
        (commits) => this.unmerged.set(commits ?? []),
      );
    });
  }

  protected async delete(): Promise<void> {
    const id = this.dialog().repositoryId;
    const name = this.name();
    const call = () =>
      ReferencesService.DeleteBranch(
        id,
        {
          name,
          local: this.local,
          remote: this.remote,
          force: this.force || this.unmerged().length > 0,
        },
        false,
      );
    const outcome = this.local
      ? await this.actions.runUndoable(id, 'Delete branch', `Deleted ${name}`, call)
      : await this.operations.runOutcome('Delete branch', call);
    if (outcome) this.dialogs.close();
  }
}

/** Rename a branch, and when asked its branch on the remote. */
@Component({
  selector: 'app-rename-branch-dialog',
  imports: [DialogFrame, FormsModule, CommandPreview],
  template: `
    <app-dialog-frame [title]="'Rename ' + oldName()" (closed)="dialogs.close()">
      <label class="field">
        <span class="field-label">New name</span>
        <input
          class="text-input"
          [ngModel]="name()"
          (ngModelChange)="name.set($event)"
          (keydown.enter)="rename()"
          autofocus
        />
      </label>
      @if (upstream()) {
        <label class="check"
          ><input
            type="checkbox"
            class="checkbox"
            [ngModel]="onRemote()"
            (ngModelChange)="onRemote.set($event)"
          />
          Also rename {{ upstream() }}</label
        >
      }
      <app-command-preview [commands]="plan.commands()" />
      <ng-container dialog-footer>
        <span class="footer-note">{{ plan.problem() }}</span>
        <button type="button" class="button" (click)="dialogs.close()">Cancel</button>
        <button type="button" class="button primary" [disabled]="!ready()" (click)="rename()">
          Rename
        </button>
      </ng-container>
    </app-dialog-frame>
  `,
  styles: `
    .check {
      display: flex;
      align-items: center;
      gap: 8px;
    }
  `,
})
export class RenameBranchDialog {
  readonly dialog = input.required<OpenDialog>();
  protected readonly dialogs = inject(DialogStore);
  private readonly operations = inject(OperationsStore);
  protected readonly oldName = computed(() => String(this.dialog().data['name'] ?? ''));
  protected readonly upstream = computed(() => String(this.dialog().data['upstream'] ?? ''));
  protected readonly name = signal('');
  protected readonly onRemote = signal(false);
  protected readonly ready = computed(
    () => !!this.name().trim() && this.name().trim() !== this.oldName(),
  );
  protected readonly plan = plannedCommands(() =>
    this.ready()
      ? ReferencesService.RenameBranch(
          this.dialog().repositoryId,
          this.oldName(),
          this.name().trim(),
          this.onRemote(),
          true,
        )
      : undefined,
  );

  constructor() {
    queueMicrotask(() => this.name.set(this.oldName()));
  }

  protected async rename(): Promise<void> {
    if (!this.ready()) return;
    const outcome = await this.operations.runOutcome('Rename branch', () =>
      ReferencesService.RenameBranch(
        this.dialog().repositoryId,
        this.oldName(),
        this.name().trim(),
        this.onRemote(),
        false,
      ),
    );
    if (outcome) this.dialogs.close();
  }
}

/** A checkout that would overwrite local changes: stash and reapply,
 * discard, or cancel. */
@Component({
  selector: 'app-checkout-dialog',
  imports: [DialogFrame],
  template: `
    <app-dialog-frame
      [title]="'Check out ' + reference()"
      subtitle="Local changes would be overwritten."
      (closed)="dialogs.close()"
    >
      <p class="muted">{{ message() }}</p>
      <ng-container dialog-footer>
        <button type="button" class="button" (click)="dialogs.close()">Cancel</button>
        <button type="button" class="button danger" (click)="run('discard')">Discard them</button>
        <button type="button" class="button primary" (click)="run('stash')">
          Stash and reapply
        </button>
      </ng-container>
    </app-dialog-frame>
  `,
  styles: `
    p {
      margin: 0;
      white-space: pre-wrap;
    }
  `,
})
export class CheckoutDialog {
  readonly dialog = input.required<OpenDialog>();
  protected readonly dialogs = inject(DialogStore);
  private readonly operations = inject(OperationsStore);
  private readonly actions = inject(RepositoryActions);
  protected readonly reference = computed(() => String(this.dialog().data['reference'] ?? ''));
  protected readonly message = computed(() => String(this.dialog().data['message'] ?? ''));

  protected async run(localChanges: string): Promise<void> {
    const id = this.dialog().repositoryId;
    const options = {
      reference: this.reference(),
      localChanges,
      track: !!this.dialog().data['track'],
    };
    const outcome = await this.actions.runUndoable(id, 'Checkout', 'Discarded local changes', () =>
      ReferencesService.Checkout(id, options, false),
    );
    if (outcome) this.dialogs.close();
  }
}

/** New tag: lightweight, annotated or signed, on any commit, pushed or not. */
@Component({
  selector: 'app-tag-dialog',
  imports: [DialogFrame, FormsModule, CommandPreview],
  template: `
    <app-dialog-frame
      title="New tag"
      [subtitle]="'On ' + (commit() || 'the current commit')"
      (closed)="dialogs.close()"
    >
      <label class="field">
        <span class="field-label">Name</span>
        <input
          class="text-input"
          placeholder="v1.2.0"
          [ngModel]="name()"
          (ngModelChange)="name.set($event)"
          autofocus
        />
      </label>
      <label class="field">
        <span class="field-label">Message (makes an annotated tag)</span>
        <textarea
          class="text-area"
          rows="3"
          [ngModel]="message()"
          (ngModelChange)="message.set($event)"
        ></textarea>
      </label>
      <div class="checks">
        <label
          ><input
            type="checkbox"
            class="checkbox"
            [ngModel]="sign()"
            (ngModelChange)="sign.set($event)"
          />
          Sign</label
        >
        <label
          ><input
            type="checkbox"
            class="checkbox"
            [ngModel]="move()"
            (ngModelChange)="move.set($event)"
          />
          Move it if it exists</label
        >
        <label
          ><input
            type="checkbox"
            class="checkbox"
            [ngModel]="push()"
            (ngModelChange)="push.set($event)"
          />
          Push to {{ remote() || 'the remote' }}</label
        >
      </div>
      <app-command-preview [commands]="plan.commands()" />
      <ng-container dialog-footer>
        <span class="footer-note">{{ plan.problem() }}</span>
        <button type="button" class="button" (click)="dialogs.close()">Cancel</button>
        <button type="button" class="button primary" [disabled]="!name().trim()" (click)="create()">
          Create tag
        </button>
      </ng-container>
    </app-dialog-frame>
  `,
  styles: `
    .checks {
      display: flex;
      gap: 18px;
    }
    .checks label {
      display: flex;
      align-items: center;
      gap: 6px;
    }
  `,
})
export class TagDialog {
  readonly dialog = input.required<OpenDialog>();
  protected readonly dialogs = inject(DialogStore);
  private readonly operations = inject(OperationsStore);
  private readonly sessions = inject(SessionsStore);
  protected readonly commit = computed(() => String(this.dialog().data['commit'] ?? ''));
  protected readonly remote = computed(
    () => this.sessions.session(this.dialog().repositoryId).remotes()[0]?.name ?? '',
  );
  protected readonly name = signal('');
  protected readonly message = signal('');
  protected readonly sign = signal(false);
  protected readonly move = signal(false);
  protected readonly push = signal(false);
  protected readonly plan = plannedCommands(() =>
    this.name().trim()
      ? ReferencesService.CreateTag(this.dialog().repositoryId, this.options(), true)
      : undefined,
  );

  private options() {
    return {
      name: this.name().trim(),
      commit: this.commit(),
      message: this.message(),
      sign: this.sign(),
      move: this.move(),
      push: this.push(),
      remote: this.remote(),
    };
  }

  protected async create(): Promise<void> {
    const outcome = await this.operations.runOutcome('Create tag', () =>
      ReferencesService.CreateTag(this.dialog().repositoryId, this.options(), false),
    );
    if (outcome) this.dialogs.close();
  }
}
