import { Component, computed, inject, input, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import type { Remote } from '@backend/domain';
import { Service as RemotesService } from '@backend/features/remotes';
import { Service as RepositoriesService } from '@backend/features/repositories';
import { Service as SettingsService } from '@backend/features/settings';
import { Service as WorktreesService } from '@backend/features/worktrees';
import type { Value } from '@backend/shared/gitconfiguration';
import { DialogStore, type OpenDialog } from '@core/dialogs/dialog-store';
import { OperationsStore } from '@core/operations/operations-store';
import { SessionsStore } from '@core/workspace/sessions-store';
import { WorkspaceStore } from '@core/workspace/workspace-store';
import { DialogFrame } from '@shared/dialog-frame';

type Tab = 'remotes' | 'identity' | 'branches' | 'advanced';

/** Repository settings (mockup 18): remotes, identity, branches, advanced. */
@Component({
  selector: 'app-repository-settings',
  imports: [DialogFrame, FormsModule],
  template: `
    <app-dialog-frame
      [title]="(repository()?.name ?? 'Repository') + ' settings'"
      [width]="760"
      (closed)="dialogs.close()"
    >
      <div class="tabs">
        @for (item of tabs; track item.id) {
          <button
            type="button"
            class="button small"
            [class.primary]="tab() === item.id"
            (click)="tab.set(item.id)"
          >
            {{ item.label }}
          </button>
        }
      </div>
      @switch (tab()) {
        @case ('remotes') {
          <table>
            <thead>
              <tr>
                <th>Name</th>
                <th>Fetch address</th>
                <th>Push address</th>
                <th></th>
              </tr>
            </thead>
            <tbody>
              @for (remote of remotes(); track remote.name) {
                <tr>
                  <td>{{ remote.name }}</td>
                  <td>
                    <input class="text-input" [(ngModel)]="remote.fetchUrl" />
                  </td>
                  <td>
                    <input
                      class="text-input"
                      [(ngModel)]="remote.pushUrl"
                      placeholder="Same as fetch"
                    />
                  </td>
                  <td class="actions">
                    <button type="button" class="button small" (click)="saveRemote(remote)">
                      Save
                    </button>
                    <button type="button" class="button small" (click)="test(remote.fetchUrl)">
                      Test
                    </button>
                    <button
                      type="button"
                      class="button small"
                      (click)="switchProtocol(remote.name)"
                    >
                      {{ remote.fetchUrl.startsWith('http') ? 'SSH' : 'HTTPS' }}
                    </button>
                    <button
                      type="button"
                      class="button small danger"
                      (click)="removeRemote(remote.name)"
                    >
                      Remove
                    </button>
                  </td>
                </tr>
              }
            </tbody>
          </table>
          <div class="row">
            <input class="text-input" placeholder="Name" [(ngModel)]="newName" />
            <input class="text-input grow" placeholder="Address" [(ngModel)]="newUrl" />
            <button
              type="button"
              class="button"
              [disabled]="!newName.trim() || !newUrl.trim()"
              (click)="addRemote()"
            >
              Add remote
            </button>
          </div>
        }
        @case ('identity') {
          <p class="muted">Leave a field empty to use the global value.</p>
          @for (value of gitValues(); track value.key) {
            @if (identityKeys.includes(value.key)) {
              <label class="field">
                <span class="field-label"
                  >{{ value.key }}
                  <span class="muted">{{ value.set ? '(' + value.scope + ')' : '' }}</span></span
                >
                <input
                  class="text-input"
                  [value]="value.scope === 'local' ? value.value : ''"
                  [placeholder]="value.scope !== 'local' ? value.value : ''"
                  (change)="setGit(value.key, $any($event.target).value)"
                />
              </label>
            }
          }
        }
        @case ('branches') {
          <label class="field">
            <span class="field-label">"Push" in the commit box</span>
            <select
              class="select"
              [ngModel]="overrides()['synchronization.pushAfterCommit'] ?? ''"
              (ngModelChange)="setOverride('synchronization.pushAfterCommit', $event)"
            >
              <option value="">Use the global setting</option>
              <option value="true">Checked by default</option>
              <option value="false">Not checked by default</option>
            </select>
          </label>
          <label class="field">
            <span class="field-label">Protected branches (patterns, comma separated)</span>
            <input
              class="text-input"
              [ngModel]="overrides()['references.protectedBranches'] ?? ''"
              placeholder="main, master, develop, release/*"
              (change)="setOverride('references.protectedBranches', $any($event.target).value)"
            />
            <span class="field-hint"
              >No force push, no delete, and a warning before committing directly.</span
            >
          </label>
          @for (value of gitValues(); track value.key) {
            @if (value.key === 'pull.rebase' || value.key === 'pull.ff') {
              <label class="field">
                <span class="field-label"
                  >{{ value.key }}
                  <span class="muted">{{ value.set ? '(' + value.scope + ')' : '' }}</span></span
                >
                <input
                  class="text-input"
                  [value]="value.scope === 'local' ? value.value : ''"
                  [placeholder]="value.value"
                  (change)="setGit(value.key, $any($event.target).value)"
                />
              </label>
            }
          }
        }
        @case ('advanced') {
          <label class="field">
            <span class="field-label"
              >Issue link patterns (JSON: [{{ '{' }}"pattern": "ABC-\\d+", "url":
              "https://jira.example.com/browse/$0"{{ '}' }}])</span
            >
            <textarea
              class="text-area"
              rows="3"
              [ngModel]="overrides()['links.patterns'] ?? ''"
              (change)="setOverride('links.patterns', $any($event.target).value)"
            ></textarea>
          </label>
          <label class="field">
            <span class="field-label">Worktree folder</span>
            <input
              class="text-input"
              [ngModel]="overrides()['worktrees.folder'] ?? ''"
              placeholder="../{name}.worktrees"
              (change)="setOverride('worktrees.folder', $any($event.target).value)"
            />
          </label>
          <label class="field">
            <span class="field-label">Background fetch (minutes, 0 turns it off)</span>
            <input
              class="text-input"
              [ngModel]="overrides()['sourceControl.fetchIntervalMinutes'] ?? ''"
              placeholder="10"
              (change)="
                setOverride('sourceControl.fetchIntervalMinutes', $any($event.target).value)
              "
            />
          </label>
          <label class="check">
            <input
              type="checkbox"
              class="checkbox"
              [checked]="repository()?.trusted"
              (change)="trust($any($event.target).checked)"
            />
            Trust this repository: its own configuration may run programs (fsmonitor, external
            diffs) during reads
          </label>
        }
      }
      <ng-container dialog-footer>
        <button type="button" class="button primary" (click)="dialogs.close()">Done</button>
      </ng-container>
    </app-dialog-frame>
  `,
  styles: `
    .tabs {
      display: flex;
      gap: 6px;
    }
    table {
      width: 100%;
      border-collapse: collapse;
    }
    th {
      text-align: left;
      color: var(--color-text-subtle);
      font-weight: 500;
      padding: 4px;
    }
    td {
      padding: 4px;
    }
    td input {
      height: 28px;
    }
    .actions {
      display: flex;
      gap: 4px;
    }
    .row {
      display: flex;
      gap: 8px;
    }
    .grow {
      flex: 1;
    }
    .check {
      display: flex;
      align-items: center;
      gap: 8px;
    }
    p {
      margin: 0;
    }
  `,
})
export class RepositorySettingsDialog {
  readonly dialog = input.required<OpenDialog>();
  protected readonly dialogs = inject(DialogStore);
  private readonly operations = inject(OperationsStore);
  private readonly sessions = inject(SessionsStore);
  private readonly workspace = inject(WorkspaceStore);
  protected readonly tabs: { id: Tab; label: string }[] = [
    { id: 'remotes', label: 'Remotes' },
    { id: 'identity', label: 'Identity' },
    { id: 'branches', label: 'Branches' },
    { id: 'advanced', label: 'Advanced' },
  ];
  protected readonly identityKeys = [
    'user.name',
    'user.email',
    'user.signingKey',
    'commit.gpgSign',
    'gpg.format',
    'commit.template',
  ];
  protected readonly tab = signal<Tab>('remotes');
  protected readonly remotes = signal<Remote[]>([]);
  protected readonly gitValues = signal<Value[]>([]);
  protected readonly overrides = signal<Record<string, string>>({});
  protected readonly repository = computed(() =>
    this.workspace
      .repositories()
      .find((repository) => repository.id === this.dialog().repositoryId),
  );
  protected newName = '';
  protected newUrl = '';

  constructor() {
    queueMicrotask(() => {
      const tab = this.dialog().data['tab'] as Tab | undefined;
      if (tab) this.tab.set(tab);
      void this.load();
    });
  }

  private get id(): string {
    return this.dialog().repositoryId;
  }

  private async load(): Promise<void> {
    this.remotes.set(
      ((await RemotesService.List(this.id).catch(() => [])) ?? []).map((remote) => ({
        ...remote,
        pushUrl: remote.pushUrl === remote.fetchUrl ? '' : remote.pushUrl,
      })),
    );
    this.gitValues.set((await SettingsService.GitConfiguration(this.id).catch(() => [])) ?? []);
    this.overrides.set((await SettingsService.RepositoryValues(this.id).catch(() => ({}))) ?? {});
    void this.sessions.session(this.id).refreshRemotes();
  }

  protected async saveRemote(remote: Remote): Promise<void> {
    await this.operations.run('Save remote', () =>
      RemotesService.Update(this.id, remote.name, remote.fetchUrl, remote.pushUrl),
    );
    await this.load();
  }

  protected async test(url: string): Promise<void> {
    const result = await this.operations.run('Test address', () =>
      RemotesService.Test(this.id, url),
    );
    if (result) this.operations.notify('success', 'Address answers', result);
  }

  protected async switchProtocol(name: string): Promise<void> {
    await this.operations.run('Switch protocol', () => RemotesService.Switch(this.id, name));
    await this.load();
  }

  protected async removeRemote(name: string): Promise<void> {
    const confirmed = await this.dialogs.confirm({
      title: `Remove ${name}?`,
      message: 'The remote and its remote branches are removed from this repository.',
      confirm: 'Remove',
      danger: true,
    });
    if (!confirmed) return;
    // The confirmation replaced this dialog's place; reopen afterwards.
    await this.operations.run('Remove remote', () => RemotesService.Remove(this.id, name));
    await this.load();
  }

  protected async addRemote(): Promise<void> {
    await this.operations.run('Add remote', () =>
      RemotesService.Add(
        this.id,
        {
          name: this.newName.trim(),
          fetchUrl: this.newUrl.trim(),
          pushUrl: '',
          host: '',
          owner: '',
          project: '',
          webUrl: '',
          accountId: '',
        },
        true,
      ),
    );
    this.newName = '';
    this.newUrl = '';
    await this.load();
  }

  protected async setGit(key: string, value: string): Promise<void> {
    await this.operations.run('Save setting', () =>
      SettingsService.SetGitConfiguration(this.id, false, key, value.trim()),
    );
    await this.load();
  }

  protected async setOverride(key: string, value: string): Promise<void> {
    await this.operations.run('Save setting', () =>
      SettingsService.SetRepository(this.id, key, value.trim()),
    );
    await this.load();
  }

  protected async trust(trusted: boolean): Promise<void> {
    await this.operations.run('Trust', () => RepositoriesService.Trust(this.id, trusted));
  }
}

/** Add a remote and fetch it. */
@Component({
  selector: 'app-add-remote-dialog',
  imports: [DialogFrame, FormsModule],
  template: `
    <app-dialog-frame title="Add remote" (closed)="dialogs.close()">
      <label class="field"
        ><span class="field-label">Name</span
        ><input class="text-input" [(ngModel)]="name" autofocus
      /></label>
      <label class="field"
        ><span class="field-label">Address</span><input class="text-input" [(ngModel)]="url"
      /></label>
      <ng-container dialog-footer>
        <button type="button" class="button" (click)="dialogs.close()">Cancel</button>
        <button
          type="button"
          class="button primary"
          [disabled]="!name.trim() || !url.trim()"
          (click)="add()"
        >
          Add and fetch
        </button>
      </ng-container>
    </app-dialog-frame>
  `,
})
export class AddRemoteDialog {
  readonly dialog = input.required<OpenDialog>();
  protected readonly dialogs = inject(DialogStore);
  private readonly operations = inject(OperationsStore);
  protected name = 'origin';
  protected url = '';

  protected async add(): Promise<void> {
    const id = this.dialog().repositoryId;
    this.dialogs.close();
    await this.operations.run('Add remote', () =>
      RemotesService.Add(
        id,
        {
          name: this.name.trim(),
          fetchUrl: this.url.trim(),
          pushUrl: '',
          host: '',
          owner: '',
          project: '',
          webUrl: '',
          accountId: '',
        },
        true,
      ),
    );
  }
}

/** Add a worktree for a new or existing branch. */
@Component({
  selector: 'app-add-worktree-dialog',
  imports: [DialogFrame, FormsModule],
  template: `
    <app-dialog-frame
      title="Add worktree"
      subtitle="A second working copy of this repository, on another branch, in another folder."
      (closed)="dialogs.close()"
    >
      <label class="field"
        ><span class="field-label">Branch</span
        ><input class="text-input" [(ngModel)]="branch" (ngModelChange)="suggest()" autofocus
      /></label>
      <label class="check"
        ><input type="checkbox" class="checkbox" [(ngModel)]="newBranch" /> Create the branch</label
      >
      <label class="field"
        ><span class="field-label">Folder</span><input class="text-input" [(ngModel)]="path"
      /></label>
      <ng-container dialog-footer>
        <button type="button" class="button" (click)="dialogs.close()">Cancel</button>
        <button type="button" class="button primary" [disabled]="!branch.trim()" (click)="add()">
          Add worktree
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
export class AddWorktreeDialog {
  readonly dialog = input.required<OpenDialog>();
  protected readonly dialogs = inject(DialogStore);
  private readonly operations = inject(OperationsStore);
  private readonly workspace = inject(WorkspaceStore);
  protected branch = '';
  protected newBranch = false;
  protected path = '';

  constructor() {
    queueMicrotask(() => {
      this.branch = String(this.dialog().data['branch'] ?? '');
      this.newBranch = !this.branch;
      this.suggest();
    });
  }

  protected suggest(): void {
    if (!this.branch.trim()) return;
    void WorktreesService.DefaultPath(this.dialog().repositoryId, this.branch.trim()).then(
      (path) => (this.path = path ?? ''),
    );
  }

  protected async add(): Promise<void> {
    const outcome = await this.operations.runOutcome('Add worktree', () =>
      WorktreesService.Add(
        this.dialog().repositoryId,
        {
          path: this.path.trim(),
          branch: this.branch.trim(),
          newBranch: this.newBranch,
          base: '',
        },
        false,
      ),
    );
    if (outcome) {
      this.dialogs.close();
      void this.workspace.add(this.path.trim());
    }
  }
}
