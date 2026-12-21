import { Component, computed, inject, input, signal } from '@angular/core';
import { TRASH } from '@core/runtime/desktop-host';
import { FormsModule } from '@angular/forms';
import { Service as PatchesService } from '@backend/features/patches';
import { Service as StashesService } from '@backend/features/stashes';
import { Service as WorkingCopyService } from '@backend/features/workingcopy';
import { RepositoryActions } from '@core/commands/repository-actions';
import { DialogStore, type OpenDialog } from '@core/dialogs/dialog-store';
import { OperationsStore } from '@core/operations/operations-store';
import { SessionsStore } from '@core/workspace/sessions-store';
import { CommandPreview } from '@shared/command-preview';
import { DialogFrame } from '@shared/dialog-frame';
import { plannedCommands } from './planned';

/** Stash: message, what to include, keep staged changes. */
@Component({
  selector: 'app-stash-dialog',
  imports: [DialogFrame, FormsModule, CommandPreview],
  template: `
    <app-dialog-frame
      title="Stash changes"
      [subtitle]="paths().length ? paths().join(', ') : 'Put the changes aside without committing.'"
      (closed)="dialogs.close()"
    >
      <label class="field">
        <span class="field-label">Message</span>
        <input
          class="text-input"
          [ngModel]="message()"
          (ngModelChange)="message.set($event)"
          (keydown.enter)="save()"
          autofocus
        />
      </label>
      <div class="checks">
        <label
          ><input
            type="checkbox"
            class="checkbox"
            [ngModel]="untracked()"
            (ngModelChange)="untracked.set($event)"
          />
          Include untracked files</label
        >
        <label
          ><input
            type="checkbox"
            class="checkbox"
            [ngModel]="keepIndex()"
            (ngModelChange)="keepIndex.set($event)"
          />
          Keep staged changes</label
        >
        <label
          ><input
            type="checkbox"
            class="checkbox"
            [ngModel]="stagedOnly()"
            (ngModelChange)="stagedOnly.set($event)"
          />
          Only staged changes</label
        >
      </div>
      <app-command-preview [commands]="plan.commands()" />
      <ng-container dialog-footer>
        <button type="button" class="button" (click)="dialogs.close()">Cancel</button>
        <button type="button" class="button primary" (click)="save()">Stash</button>
      </ng-container>
    </app-dialog-frame>
  `,
  styles: `
    .checks {
      display: flex;
      flex-wrap: wrap;
      gap: 14px;
    }
    .checks label {
      display: flex;
      align-items: center;
      gap: 6px;
    }
  `,
})
export class StashDialog {
  readonly dialog = input.required<OpenDialog>();
  protected readonly dialogs = inject(DialogStore);
  private readonly operations = inject(OperationsStore);
  protected readonly paths = computed(() => (this.dialog().data['paths'] as string[]) ?? []);
  protected readonly message = signal('');
  protected readonly untracked = signal(true);
  protected readonly keepIndex = signal(false);
  protected readonly stagedOnly = signal(false);
  protected readonly plan = plannedCommands(() =>
    StashesService.Save(this.dialog().repositoryId, this.options(), true),
  );

  private options() {
    return {
      message: this.message().trim(),
      keepIndex: this.keepIndex(),
      includeUntracked: this.untracked() && !this.stagedOnly(),
      stagedOnly: this.stagedOnly(),
      paths: this.paths(),
    };
  }

  protected async save(): Promise<void> {
    this.dialogs.close();
    await this.operations.runOutcome('Stash', () =>
      StashesService.Save(this.dialog().repositoryId, this.options(), false),
    );
  }
}

/** Discard: the files, and what happens to untracked ones. */
@Component({
  selector: 'app-discard-dialog',
  imports: [DialogFrame, FormsModule, CommandPreview],
  template: `
    <app-dialog-frame
      title="Discard changes"
      [subtitle]="
        'The changes are thrown away. Tracked files get a safety stash; untracked ones go to the ' +
        trash +
        '.'
      "
      [width]="560"
      (closed)="dialogs.close()"
    >
      <div class="files">
        @for (path of allPaths(); track path) {
          <label
            ><input
              type="checkbox"
              class="checkbox"
              [checked]="chosen().has(path)"
              (change)="toggle(path)"
            />
            <code>{{ path }}</code></label
          >
        }
      </div>
      <app-command-preview [commands]="plan.commands()" />
      <ng-container dialog-footer>
        <button type="button" class="button" (click)="dialogs.close()">Cancel</button>
        <button type="button" class="button danger" [disabled]="!chosen().size" (click)="discard()">
          Discard {{ chosen().size }}
          {{ chosen().size === 1 ? 'file' : 'files' }}
        </button>
      </ng-container>
    </app-dialog-frame>
  `,
  styles: `
    .files {
      display: flex;
      flex-direction: column;
      gap: 4px;
      max-height: 260px;
      overflow: auto;
    }
    .files label {
      display: flex;
      align-items: center;
      gap: 8px;
    }
    code {
      font-family: var(--font-mono);
      font-size: var(--text-sm);
    }
  `,
})
export class DiscardDialog {
  readonly dialog = input.required<OpenDialog>();
  protected readonly trash = TRASH;
  protected readonly dialogs = inject(DialogStore);
  private readonly operations = inject(OperationsStore);
  private readonly sessions = inject(SessionsStore);
  private readonly actions = inject(RepositoryActions);
  protected readonly allPaths = computed(() => {
    const given = this.dialog().data['paths'] as string[] | undefined;
    if (given?.length) return given;
    const workingCopy = this.sessions.session(this.dialog().repositoryId).workingCopy();
    return [
      ...new Set(
        [...(workingCopy.unstaged ?? []), ...(workingCopy.staged ?? [])].map((entry) => entry.path),
      ),
    ];
  });
  protected readonly chosen = signal(new Set<string>());
  protected readonly plan = plannedCommands(() =>
    this.chosen().size
      ? WorkingCopyService.DiscardFiles(this.dialog().repositoryId, [...this.chosen()], true)
      : undefined,
  );

  constructor() {
    queueMicrotask(() => this.chosen.set(new Set(this.allPaths())));
  }

  protected toggle(path: string): void {
    const next = new Set(this.chosen());
    if (next.has(path)) next.delete(path);
    else next.add(path);
    this.chosen.set(next);
  }

  protected async discard(): Promise<void> {
    this.dialogs.close();
    const outcome = await this.operations.runOutcome('Discard', () =>
      WorkingCopyService.DiscardFiles(this.dialog().repositoryId, [...this.chosen()], false),
    );
    if (outcome) this.actions.offerUndo('Discarded changes');
  }
}

/** Apply a patch from the clipboard or pasted text, checked first. */
@Component({
  selector: 'app-patch-dialog',
  imports: [DialogFrame, FormsModule],
  template: `
    <app-dialog-frame title="Apply a patch" [width]="640" (closed)="dialogs.close()">
      <textarea
        class="text-area code"
        rows="12"
        placeholder="Paste a patch"
        [ngModel]="patch()"
        (ngModelChange)="patch.set($event); checked.set('')"
      ></textarea>
      <div class="row">
        <select
          class="select"
          [ngModel]="target()"
          (ngModelChange)="target.set($event); checked.set('')"
        >
          <option value="workingCopy">To the working copy</option>
          <option value="index">To the index (staged)</option>
          <option value="commits">As commits (git am)</option>
        </select>
        <button type="button" class="button" (click)="paste()">Paste from clipboard</button>
        <button type="button" class="button" [disabled]="!patch().trim()" (click)="check()">
          Check
        </button>
        <span class="muted">{{ checked() }}</span>
      </div>
      <ng-container dialog-footer>
        <button type="button" class="button" (click)="dialogs.close()">Cancel</button>
        <button type="button" class="button primary" [disabled]="!patch().trim()" (click)="apply()">
          Apply
        </button>
      </ng-container>
    </app-dialog-frame>
  `,
  styles: `
    .row {
      display: flex;
      align-items: center;
      gap: 8px;
    }
    textarea {
      font-family: var(--font-mono);
    }
  `,
})
export class PatchDialog {
  readonly dialog = input.required<OpenDialog>();
  protected readonly dialogs = inject(DialogStore);
  private readonly operations = inject(OperationsStore);
  protected readonly patch = signal('');
  protected readonly target = signal('workingCopy');
  protected readonly checked = signal('');

  protected async paste(): Promise<void> {
    this.patch.set(await navigator.clipboard.readText());
  }

  protected async check(): Promise<void> {
    const result = await this.operations.run('Check patch', () =>
      PatchesService.Check(this.dialog().repositoryId, {
        patch: this.patch(),
        target: this.target(),
      }),
    );
    this.checked.set(result ?? 'It does not apply.');
  }

  protected async apply(): Promise<void> {
    const outcome = await this.operations.runOutcome('Apply patch', () =>
      PatchesService.Apply(this.dialog().repositoryId, {
        patch: this.patch(),
        target: this.target(),
      }),
    );
    if (outcome) this.dialogs.close();
  }
}
