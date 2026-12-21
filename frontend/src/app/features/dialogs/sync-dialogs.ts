import { Component, computed, inject, input, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import {
  Service as SynchronizationService,
  type PushBranch,
  type PushPlan,
} from '@backend/features/synchronization';
import { DialogStore, type OpenDialog } from '@core/dialogs/dialog-store';
import { OperationsStore } from '@core/operations/operations-store';
import { ViewPreferences } from '@core/preferences/view-preferences';
import { SettingsStore } from '@core/settings/settings-store';
import { SessionsStore } from '@core/workspace/sessions-store';
import { CommandPreview } from '@shared/command-preview';
import { DialogFrame } from '@shared/dialog-frame';
import { plannedCommands } from './planned';

/** Pull (mockup 05): remote, branch, and how, with the defaults of Git's
 * configuration. Choices are remembered per repository when asked. */
@Component({
  selector: 'app-pull-dialog',
  imports: [DialogFrame, FormsModule, CommandPreview],
  template: `
    <app-dialog-frame
      title="Pull"
      [subtitle]="'Into ' + (branch() || 'HEAD')"
      (closed)="dialogs.close()"
    >
      <div class="row">
        <label class="field grow">
          <span class="field-label">Remote</span>
          <select class="select" [ngModel]="remote()" (ngModelChange)="remote.set($event)">
            @for (name of remotes(); track name) {
              <option [value]="name">{{ name }}</option>
            }
          </select>
        </label>
        <label class="field grow">
          <span class="field-label">Branch</span>
          <input
            class="text-input"
            [ngModel]="remoteBranch()"
            (ngModelChange)="remoteBranch.set($event)"
          />
        </label>
      </div>
      <div class="modes">
        <label
          ><input
            type="radio"
            name="pull-mode"
            value="merge"
            [ngModel]="mode()"
            (ngModelChange)="mode.set($event)"
          />
          Merge</label
        >
        <label
          ><input
            type="radio"
            name="pull-mode"
            value="rebase"
            [ngModel]="mode()"
            (ngModelChange)="mode.set($event)"
          />
          Rebase</label
        >
        <label
          ><input
            type="radio"
            name="pull-mode"
            value="fastForward"
            [ngModel]="mode()"
            (ngModelChange)="mode.set($event)"
          />
          Fast-forward only</label
        >
      </div>
      <div class="checks">
        <label
          ><input
            type="checkbox"
            class="checkbox"
            [ngModel]="autostash()"
            (ngModelChange)="autostash.set($event)"
          />
          Stash local changes first</label
        >
        @if (mode() === 'merge') {
          <label
            ><input
              type="checkbox"
              class="checkbox"
              [ngModel]="noFastForward()"
              (ngModelChange)="noFastForward.set($event)"
            />
            Always create a merge commit</label
          >
        }
        <label
          ><input
            type="checkbox"
            class="checkbox"
            [ngModel]="submodules()"
            (ngModelChange)="submodules.set($event)"
          />
          Update submodules</label
        >
        <label
          ><input
            type="checkbox"
            class="checkbox"
            [ngModel]="prune()"
            (ngModelChange)="prune.set($event)"
          />
          Prune</label
        >
        <label
          ><input type="checkbox" class="checkbox" [(ngModel)]="remember" /> Remember these
          choices</label
        >
      </div>
      <app-command-preview [commands]="plan.commands()" />
      <ng-container dialog-footer>
        <button type="button" class="button" (click)="dialogs.close()">Cancel</button>
        <button type="button" class="button primary" [disabled]="!remote()" (click)="pull()">
          Pull
        </button>
      </ng-container>
    </app-dialog-frame>
  `,
  styles: `
    .row {
      display: flex;
      gap: 10px;
    }
    .grow {
      flex: 1;
    }
    .modes,
    .checks {
      display: flex;
      flex-wrap: wrap;
      gap: 14px;
    }
    .modes label,
    .checks label {
      display: flex;
      align-items: center;
      gap: 6px;
    }
  `,
})
export class PullDialog {
  readonly dialog = input.required<OpenDialog>();
  protected readonly dialogs = inject(DialogStore);
  private readonly operations = inject(OperationsStore);
  private readonly sessions = inject(SessionsStore);
  private readonly preferences = inject(ViewPreferences);
  protected readonly remote = signal('');
  protected readonly remoteBranch = signal('');
  protected readonly mode = signal('merge');
  protected readonly autostash = signal(false);
  protected readonly noFastForward = signal(false);
  protected readonly submodules = signal(false);
  protected readonly prune = signal(false);
  protected remember = false;
  protected readonly remotes = computed(() =>
    this.sessions
      .session(this.dialog().repositoryId)
      .remotes()
      .map((remote) => remote.name),
  );
  protected readonly branch = computed(
    () => this.sessions.session(this.dialog().repositoryId).references().branch,
  );
  protected readonly plan = plannedCommands(() =>
    this.remote()
      ? SynchronizationService.Pull(this.dialog().repositoryId, this.options(), true)
      : undefined,
  );

  constructor() {
    queueMicrotask(async () => {
      const id = this.dialog().repositoryId;
      const defaults = await SynchronizationService.PullDefaults(id).catch(() => undefined);
      const options = this.preferences.remembered(
        'pull',
        id,
        defaults ?? {
          remote: this.remotes()[0] ?? '',
          branch: this.branch(),
          mode: 'merge',
          autostash: false,
          noFastForward: false,
          submodules: false,
          prune: false,
        },
      );
      this.remote.set(options.remote || this.remotes()[0] || '');
      this.remoteBranch.set(defaults?.branch || options.branch || this.branch());
      this.mode.set(options.mode || 'merge');
      this.autostash.set(options.autostash);
      this.noFastForward.set(options.noFastForward);
      this.submodules.set(options.submodules);
      this.prune.set(options.prune);
    });
  }

  private options() {
    return {
      remote: this.remote(),
      branch: this.remoteBranch().trim(),
      mode: this.mode(),
      autostash: this.autostash(),
      noFastForward: this.noFastForward(),
      submodules: this.submodules(),
      prune: this.prune(),
    };
  }

  protected async pull(): Promise<void> {
    const id = this.dialog().repositoryId;
    if (this.remember) this.preferences.remember('pull', id, this.options());
    this.dialogs.close();
    await this.operations.runOutcome('Pull', () =>
      SynchronizationService.Pull(id, this.options(), false),
    );
  }
}

/** Push (mockup 05): a table of local branches checked against their remote
 * before the dialog opens; a push that would be rejected says so here. */
@Component({
  selector: 'app-push-dialog',
  imports: [DialogFrame, FormsModule, CommandPreview],
  template: `
    <app-dialog-frame
      title="Push"
      subtitle="Send local branches to a remote."
      [width]="640"
      (closed)="dialogs.close()"
    >
      @if (plan(); as plan) {
        <label class="field">
          <span class="field-label">Remote</span>
          <select class="select" [ngModel]="remote()" (ngModelChange)="remote.set($event)">
            @for (name of plan.remotes; track name) {
              <option [value]="name">{{ name }}</option>
            }
          </select>
        </label>
        <table>
          <thead>
            <tr>
              <th></th>
              <th>Local branch</th>
              <th>Remote branch</th>
              <th>State</th>
            </tr>
          </thead>
          <tbody>
            @for (branch of branches(); track branch.local; let index = $index) {
              <tr [class.warning]="branch.wouldReject && branch.selected">
                <td>
                  <input
                    type="checkbox"
                    class="checkbox"
                    [ngModel]="branch.selected"
                    (ngModelChange)="toggle(index, $event)"
                  />
                </td>
                <td>{{ branch.local }}</td>
                <td>
                  <input
                    class="text-input remote-name"
                    [ngModel]="branch.remote"
                    (ngModelChange)="rename(index, $event)"
                  />
                </td>
                <td class="state">
                  @if (branch.new) {
                    new
                  } @else if (branch.wouldReject) {
                    behind by {{ branch.behind }}: would be rejected
                  } @else if (branch.ahead) {
                    {{ branch.ahead }} to push
                  } @else {
                    up to date
                  }
                </td>
              </tr>
            }
          </tbody>
        </table>
        @if (rejected()) {
          <div class="reject">
            The remote has commits these branches do not. Pull first, or force with lease.
            <button type="button" class="button small" (click)="pullFirst()">Pull first</button>
          </div>
        }
        <div class="checks">
          <label
            ><input
              type="checkbox"
              class="checkbox"
              [ngModel]="tags()"
              (ngModelChange)="tags.set($event)"
            />
            Push tags</label
          >
          <label
            ><input
              type="checkbox"
              class="checkbox"
              [ngModel]="skipHooks()"
              (ngModelChange)="skipHooks.set($event)"
            />
            Skip the pre-push hook</label
          >
          @if (plan.forcePush !== 'never') {
            <label [title]="'Never on a protected branch'"
              ><input
                type="checkbox"
                class="checkbox"
                [ngModel]="force()"
                (ngModelChange)="force.set($event)"
                [disabled]="protectedSelected()"
              />
              Force with lease</label
            >
          }
        </div>
        <app-command-preview [commands]="preview.commands()" />
      }
      <ng-container dialog-footer>
        <span class="footer-note">{{ preview.problem() }}</span>
        <button type="button" class="button" (click)="dialogs.close()">Cancel</button>
        <button
          type="button"
          class="button primary"
          [disabled]="!selected().length && !tags()"
          (click)="push()"
        >
          Push
        </button>
      </ng-container>
    </app-dialog-frame>
  `,
  styles: `
    table {
      width: 100%;
      border-collapse: collapse;
    }
    th {
      text-align: left;
      color: var(--color-text-subtle);
      font-weight: 500;
      font-size: var(--text-sm);
      padding: 4px 6px;
    }
    td {
      padding: 4px 6px;
      border-top: 1px solid var(--color-border);
    }
    tr.warning td {
      color: var(--color-warning);
    }
    .remote-name {
      height: 26px;
    }
    .state {
      color: var(--color-text-muted);
      font-size: var(--text-sm);
    }
    .reject {
      display: flex;
      align-items: center;
      gap: 10px;
      padding: 8px 10px;
      border-radius: var(--radius-md);
      background: color-mix(in srgb, var(--color-warning) 12%, transparent);
    }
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
export class PushDialog {
  readonly dialog = input.required<OpenDialog>();
  protected readonly dialogs = inject(DialogStore);
  private readonly operations = inject(OperationsStore);
  protected readonly plan = signal<PushPlan | undefined>(undefined);
  protected readonly branches = signal<PushBranch[]>([]);
  protected readonly remote = signal('');
  protected readonly tags = signal(false);
  protected readonly skipHooks = signal(false);
  protected readonly force = signal(false);
  protected readonly selected = computed(() => this.branches().filter((branch) => branch.selected));
  protected readonly rejected = computed(
    () => !this.force() && this.selected().some((branch) => branch.wouldReject),
  );
  protected readonly protectedSelected = computed(() =>
    this.selected().some((branch) => branch.protected),
  );
  protected readonly preview = plannedCommands(() =>
    this.plan() && (this.selected().length || this.tags())
      ? SynchronizationService.Push(this.dialog().repositoryId, this.options(), true)
      : undefined,
  );

  constructor() {
    queueMicrotask(async () => {
      const plan = await this.operations.run('Push', () =>
        SynchronizationService.PlanPush(this.dialog().repositoryId),
      );
      if (!plan) return;
      const wanted = String(this.dialog().data['branch'] ?? '');
      this.plan.set(plan);
      this.remote.set(plan.remote);
      this.branches.set(
        (plan.branches ?? []).map((branch) => ({
          ...branch,
          selected: wanted ? branch.local === wanted : branch.selected,
        })),
      );
    });
  }

  protected toggle(index: number, selected: boolean): void {
    this.branches.update((branches) =>
      branches.map((branch, position) => (position === index ? { ...branch, selected } : branch)),
    );
  }

  protected rename(index: number, remote: string): void {
    this.branches.update((branches) =>
      branches.map((branch, position) => (position === index ? { ...branch, remote } : branch)),
    );
  }

  private options() {
    return {
      remote: this.remote(),
      branches: this.selected(),
      setUpstream: this.selected().some((branch) => branch.new),
      tags: this.tags(),
      forceWithLease: this.force() && !this.protectedSelected(),
      skipHooks: this.skipHooks(),
    };
  }

  protected pullFirst(): void {
    this.dialogs.show('pull', this.dialog().repositoryId);
  }

  protected async push(): Promise<void> {
    this.dialogs.close();
    await this.operations.runOutcome('Push', () =>
      SynchronizationService.Push(this.dialog().repositoryId, this.options(), false),
    );
  }
}

/** Fetch: one remote or all, prune, tags. */
@Component({
  selector: 'app-fetch-dialog',
  imports: [DialogFrame, FormsModule, CommandPreview],
  template: `
    <app-dialog-frame title="Fetch" (closed)="dialogs.close()">
      <label class="field">
        <span class="field-label">Remote</span>
        <select class="select" [ngModel]="remote()" (ngModelChange)="remote.set($event)">
          <option value="">All remotes</option>
          @for (name of remotes(); track name) {
            <option [value]="name">{{ name }}</option>
          }
        </select>
      </label>
      <div class="checks">
        <label
          ><input
            type="checkbox"
            class="checkbox"
            [ngModel]="prune()"
            (ngModelChange)="prune.set($event)"
          />
          Prune deleted branches</label
        >
        <label
          ><input
            type="checkbox"
            class="checkbox"
            [ngModel]="tags()"
            (ngModelChange)="tags.set($event)"
          />
          All tags</label
        >
      </div>
      <app-command-preview [commands]="plan.commands()" />
      <ng-container dialog-footer>
        <button type="button" class="button" (click)="dialogs.close()">Cancel</button>
        <button type="button" class="button primary" (click)="fetch()">Fetch</button>
      </ng-container>
    </app-dialog-frame>
  `,
  styles: `
    .checks {
      display: flex;
      gap: 14px;
    }
    .checks label {
      display: flex;
      align-items: center;
      gap: 6px;
    }
  `,
})
export class FetchDialog {
  readonly dialog = input.required<OpenDialog>();
  protected readonly dialogs = inject(DialogStore);
  private readonly operations = inject(OperationsStore);
  private readonly sessions = inject(SessionsStore);
  private readonly settings = inject(SettingsStore);
  protected readonly remote = signal('');
  protected readonly prune = signal(false);
  protected readonly tags = signal(false);
  protected readonly remotes = computed(() =>
    this.sessions
      .session(this.dialog().repositoryId)
      .remotes()
      .map((remote) => remote.name),
  );
  protected readonly plan = plannedCommands(() =>
    SynchronizationService.Fetch(
      this.dialog().repositoryId,
      { remote: this.remote(), prune: this.prune(), tags: this.tags() },
      true,
    ),
  );

  protected async fetch(): Promise<void> {
    void this.settings;
    this.dialogs.close();
    await this.operations.runOutcome('Fetch', () =>
      SynchronizationService.Fetch(
        this.dialog().repositoryId,
        { remote: this.remote(), prune: this.prune(), tags: this.tags() },
        false,
      ),
    );
  }
}
