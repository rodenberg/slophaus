import { Component, computed, inject, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import type { AddressCheck, ScannedRepository } from '@backend/domain';
import { Service as RepositoriesService } from '@backend/features/repositories';
import { Dialogs } from '@backend/features/windowing';
import { DialogStore } from '@core/dialogs/dialog-store';
import { OperationsStore } from '@core/operations/operations-store';
import { SettingsStore } from '@core/settings/settings-store';
import { WorkspaceStore } from '@core/workspace/workspace-store';
import { CommandPreview } from '@shared/command-preview';
import { DialogFrame } from '@shared/dialog-frame';

/** Clone from an address, with depth, branch, submodules and LFS (mockup 11). */
@Component({
  selector: 'app-clone-dialog',
  imports: [DialogFrame, FormsModule, CommandPreview],
  template: `
    <app-dialog-frame
      title="Clone a repository"
      subtitle="Copy a remote repository to this computer."
      [width]="600"
      (closed)="dialogs.close()"
    >
      <label class="field">
        <span class="field-label">Address</span>
        <input
          class="text-input"
          placeholder="https://github.com/owner/project.git or git@…"
          [ngModel]="url()"
          (ngModelChange)="url.set($event); check()"
          autofocus
        />
        <span
          class="field-hint"
          [class.good]="checked()?.reachable"
          [class.bad]="checked() && !checked()!.reachable"
          >{{ checkText() }}</span
        >
      </label>
      <div class="row">
        <label class="field grow">
          <span class="field-label">Destination folder</span>
          <input
            class="text-input"
            [ngModel]="destination()"
            (ngModelChange)="destination.set($event)"
          />
        </label>
        <button type="button" class="button pick" (click)="pick()">Choose…</button>
      </div>
      <div class="row">
        <label class="field grow">
          <span class="field-label">Name</span>
          <input
            class="text-input"
            [placeholder]="defaultName()"
            [ngModel]="name()"
            (ngModelChange)="name.set($event)"
          />
        </label>
        <label class="field grow">
          <span class="field-label">Branch</span>
          <input
            class="text-input"
            [placeholder]="checked()?.defaultBranch || 'default'"
            [ngModel]="branch()"
            (ngModelChange)="branch.set($event)"
          />
        </label>
        <label class="field">
          <span class="field-label">Depth</span>
          <select class="select" [ngModel]="depth()" (ngModelChange)="depth.set(+$event)">
            <option [ngValue]="0">Full history</option>
            <option [ngValue]="1">Latest commit</option>
            <option [ngValue]="50">50 commits</option>
          </select>
        </label>
      </div>
      <div class="checks">
        <label
          ><input
            type="checkbox"
            class="checkbox"
            [ngModel]="submodules()"
            (ngModelChange)="submodules.set($event)"
          />
          Submodules</label
        >
        <label
          ><input
            type="checkbox"
            class="checkbox"
            [ngModel]="largeFiles()"
            (ngModelChange)="largeFiles.set($event)"
          />
          LFS files</label
        >
        <label
          ><input
            type="checkbox"
            class="checkbox"
            [ngModel]="noCheckout()"
            (ngModelChange)="noCheckout.set($event)"
          />
          No checkout</label
        >
      </div>
      <app-command-preview
        [commands]="[
          {
            arguments: arguments(),
            note: '',
            destructive: false,
            network: true,
          },
        ]"
      />
      <ng-container dialog-footer>
        <button type="button" class="button" (click)="dialogs.close()">Cancel</button>
        <button
          type="button"
          class="button primary"
          [disabled]="!url().trim() || !destination().trim() || busy()"
          (click)="clone()"
        >
          {{ busy() ? 'Cloning…' : 'Clone' }}
        </button>
      </ng-container>
    </app-dialog-frame>
  `,
  styles: `
    .row {
      display: flex;
      gap: 10px;
      align-items: flex-end;
    }
    .grow {
      flex: 1;
    }
    .pick {
      height: 34px;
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
    .good {
      color: var(--color-success);
    }
    .bad {
      color: var(--color-warning);
    }
  `,
})
export class CloneDialog {
  protected readonly dialogs = inject(DialogStore);
  private readonly operations = inject(OperationsStore);
  private readonly workspace = inject(WorkspaceStore);
  private readonly settings = inject(SettingsStore);
  protected readonly url = signal('');
  protected readonly destination = signal(this.settings.get('general.cloneFolder'));
  protected readonly name = signal('');
  protected readonly branch = signal('');
  protected readonly depth = signal(0);
  protected readonly submodules = signal(true);
  protected readonly largeFiles = signal(true);
  protected readonly noCheckout = signal(false);
  protected readonly checked = signal<AddressCheck | undefined>(undefined);
  protected readonly checking = signal(false);
  protected readonly busy = signal(false);
  private timer: ReturnType<typeof setTimeout> | undefined;

  protected readonly defaultName = computed(() => {
    const url = this.url()
      .trim()
      .replace(/\/+$/, '')
      .replace(/\.git$/, '');
    return url.split(/[/:]/).pop() || 'repository';
  });

  protected readonly arguments = computed(() => {
    const target = (this.destination() || '…') + '/' + (this.name() || this.defaultName());
    return [
      'clone',
      ...(this.branch() ? ['--branch', this.branch()] : []),
      ...(this.depth() ? ['--depth', String(this.depth())] : []),
      ...(this.submodules() ? ['--recurse-submodules'] : []),
      ...(this.noCheckout() ? ['--no-checkout'] : []),
      '--',
      this.url().trim() || '…',
      target,
    ];
  });

  protected readonly checkText = computed(() => {
    const check = this.checked();
    if (this.checking()) return 'Checking the address…';
    if (!check) return 'The address is checked as you type.';
    if (!check.reachable) return check.message || 'Not reachable without signing in.';
    return `Reachable · default branch ${check.defaultBranch || 'unknown'} · ${check.branches} branches · ${check.tags} tags`;
  });

  protected check(): void {
    clearTimeout(this.timer);
    this.checked.set(undefined);
    const url = this.url().trim();
    if (url.length < 8) return;
    this.timer = setTimeout(async () => {
      this.checking.set(true);
      this.checked.set(await RepositoriesService.CheckAddress(url).catch(() => undefined));
      this.checking.set(false);
    }, 500);
  }

  protected async pick(): Promise<void> {
    const folder = await Dialogs.PickFolder('Clone into', this.destination());
    if (folder) this.destination.set(folder);
  }

  protected async clone(): Promise<void> {
    this.busy.set(true);
    if (!this.settings.get('general.cloneFolder')) {
      void this.settings.set('general.cloneFolder', this.destination());
    }
    const repository = await this.operations.run('Clone', () =>
      RepositoriesService.Clone('', {
        url: this.url().trim(),
        destination: this.destination().trim(),
        name: this.name().trim(),
        groupId: '',
        branch: this.branch().trim(),
        depth: this.depth(),
        submodules: this.submodules(),
        largeFiles: this.largeFiles(),
        noCheckout: this.noCheckout(),
      }),
    );
    this.busy.set(false);
    if (repository) {
      this.dialogs.close();
      await this.workspace.refreshList();
      await this.workspace.open(repository.id);
    }
  }
}

/** Create a repository: folder, default branch, first commit, .gitignore. */
@Component({
  selector: 'app-create-repository-dialog',
  imports: [DialogFrame, FormsModule],
  template: `
    <app-dialog-frame
      title="Create a repository"
      subtitle="Run git init in a folder, new or existing."
      (closed)="dialogs.close()"
    >
      <div class="row">
        <label class="field grow">
          <span class="field-label">Folder</span>
          <input class="text-input" [(ngModel)]="path" autofocus />
        </label>
        <button type="button" class="button pick" (click)="pick()">Choose…</button>
      </div>
      <label class="field">
        <span class="field-label">Default branch</span>
        <input class="text-input" [(ngModel)]="branch" />
      </label>
      <div class="field">
        <span class="field-label">.gitignore</span>
        <div class="templates">
          @for (template of templates(); track template) {
            <label
              ><input
                type="checkbox"
                class="checkbox"
                [checked]="chosen.has(template)"
                (change)="toggle(template)"
              />
              {{ template }}</label
            >
          }
        </div>
      </div>
      <label class="check"
        ><input type="checkbox" class="checkbox" [(ngModel)]="firstCommit" /> Make a first
        commit</label
      >
      <ng-container dialog-footer>
        <button type="button" class="button" (click)="dialogs.close()">Cancel</button>
        <button type="button" class="button primary" [disabled]="!path.trim()" (click)="create()">
          Create
        </button>
      </ng-container>
    </app-dialog-frame>
  `,
  styles: `
    .row {
      display: flex;
      gap: 10px;
      align-items: flex-end;
    }
    .grow {
      flex: 1;
    }
    .pick {
      height: 34px;
    }
    .templates {
      display: flex;
      flex-wrap: wrap;
      gap: 12px;
    }
    .templates label,
    .check {
      display: flex;
      align-items: center;
      gap: 6px;
    }
  `,
})
export class CreateRepositoryDialog {
  protected readonly dialogs = inject(DialogStore);
  private readonly operations = inject(OperationsStore);
  private readonly workspace = inject(WorkspaceStore);
  protected path = '';
  protected branch = 'main';
  protected firstCommit = true;
  protected readonly chosen = new Set<string>(['macOS']);
  protected readonly templates = signal<string[]>([]);

  constructor() {
    void RepositoriesService.IgnoreTemplates().then((templates) =>
      this.templates.set(templates ?? []),
    );
  }

  protected toggle(template: string): void {
    if (this.chosen.has(template)) this.chosen.delete(template);
    else this.chosen.add(template);
  }

  protected async pick(): Promise<void> {
    const folder = await Dialogs.PickFolder('Create a repository in', '');
    if (folder) this.path = folder;
  }

  protected async create(): Promise<void> {
    const repository = await this.operations.run('Create repository', () =>
      RepositoriesService.Create({
        path: this.path.trim(),
        defaultBranch: this.branch.trim(),
        firstCommit: this.firstCommit,
        ignoreTemplate: [...this.chosen],
      }),
    );
    if (repository) {
      this.dialogs.close();
      await this.workspace.refreshList();
      await this.workspace.open(repository.id);
    }
  }
}

/** Finds every repository under a folder and offers to add them. */
@Component({
  selector: 'app-scan-dialog',
  imports: [DialogFrame, FormsModule],
  template: `
    <app-dialog-frame
      title="Scan a folder"
      subtitle="Find the repositories under a folder, four levels deep."
      [width]="600"
      (closed)="dialogs.close()"
    >
      <div class="row">
        <input
          class="text-input grow"
          [(ngModel)]="folder"
          placeholder="~/Code"
          (keydown.enter)="scan()"
        />
        <button type="button" class="button" (click)="pick()">Choose…</button>
        <button type="button" class="button primary" (click)="scan()">Scan</button>
      </div>
      <div class="found">
        @for (repository of found(); track repository.path) {
          <label>
            <input
              type="checkbox"
              class="checkbox"
              [disabled]="repository.registered"
              [checked]="repository.registered || chosen().has(repository.path)"
              (change)="toggle(repository.path)"
            />
            <strong>{{ repository.name }}</strong>
            <span class="muted">{{ repository.path }}</span>
            @if (repository.registered) {
              <span class="muted">already listed</span>
            }
          </label>
        } @empty {
          <span class="muted">{{ scanned() ? 'No repositories found.' : '' }}</span>
        }
      </div>
      <ng-container dialog-footer>
        <button type="button" class="button" (click)="dialogs.close()">Cancel</button>
        <button type="button" class="button primary" [disabled]="!chosen().size" (click)="add()">
          Add {{ chosen().size || '' }}
        </button>
      </ng-container>
    </app-dialog-frame>
  `,
  styles: `
    .row {
      display: flex;
      gap: 8px;
    }
    .grow {
      flex: 1;
    }
    .found {
      display: flex;
      flex-direction: column;
      gap: 6px;
      max-height: 320px;
      overflow: auto;
    }
    .found label {
      display: flex;
      align-items: center;
      gap: 8px;
    }
  `,
})
export class ScanDialog {
  protected readonly dialogs = inject(DialogStore);
  private readonly operations = inject(OperationsStore);
  private readonly workspace = inject(WorkspaceStore);
  protected folder = '';
  protected readonly found = signal<ScannedRepository[]>([]);
  protected readonly chosen = signal(new Set<string>());
  protected readonly scanned = signal(false);

  protected async pick(): Promise<void> {
    const folder = await Dialogs.PickFolder('Scan', '');
    if (folder) {
      this.folder = folder;
      await this.scan();
    }
  }

  protected async scan(): Promise<void> {
    const found =
      (await this.operations.run('Scan', () => RepositoriesService.Scan(this.folder))) ?? [];
    this.found.set(found);
    this.chosen.set(
      new Set(
        found.filter((repository) => !repository.registered).map((repository) => repository.path),
      ),
    );
    this.scanned.set(true);
  }

  protected toggle(path: string): void {
    const next = new Set(this.chosen());
    if (next.has(path)) next.delete(path);
    else next.add(path);
    this.chosen.set(next);
  }

  protected async add(): Promise<void> {
    await this.operations.run('Add repositories', () =>
      RepositoriesService.AddMany([...this.chosen()]),
    );
    await this.workspace.refreshList();
    void this.workspace.refreshSummaries();
    this.dialogs.close();
  }
}
