import { Component, computed, inject, input, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import type { GitFlowConfiguration, GitFlowSuggestion } from '@backend/domain';
import { Service as GitFlowService } from '@backend/features/gitflow';
import { DialogStore, type OpenDialog } from '@core/dialogs/dialog-store';
import { OperationsStore } from '@core/operations/operations-store';
import { SessionsStore } from '@core/workspace/sessions-store';
import { CommandPreview } from '@shared/command-preview';
import { DialogFrame } from '@shared/dialog-frame';
import { plannedCommands } from './planned';

type Step = 'initialize' | 'start' | 'finish';

/**
 * One dialog for git flow (mockup 12): initialize, start and finish of a
 * feature, release or hotfix, with the commands it will run.
 */
@Component({
  selector: 'app-gitflow-dialog',
  imports: [DialogFrame, FormsModule, CommandPreview],
  template: `
    <app-dialog-frame title="Git flow" [width]="620" (closed)="dialogs.close()">
      @if (configuration(); as configuration) {
        @if (!configuration.initialized || step() === 'initialize') {
          <p class="muted">
            Git flow keeps production releases on one branch and ongoing work on another. These
            names are written to the gitflow.* keys of the repository.
          </p>
          <div class="grid">
            <label class="field"
              ><span class="field-label">Production branch</span
              ><input class="text-input" [(ngModel)]="configuration.production"
            /></label>
            <label class="field"
              ><span class="field-label">Development branch</span
              ><input class="text-input" [(ngModel)]="configuration.development"
            /></label>
            <label class="field"
              ><span class="field-label">Feature prefix</span
              ><input class="text-input" [(ngModel)]="configuration.feature"
            /></label>
            <label class="field"
              ><span class="field-label">Release prefix</span
              ><input class="text-input" [(ngModel)]="configuration.release"
            /></label>
            <label class="field"
              ><span class="field-label">Hotfix prefix</span
              ><input class="text-input" [(ngModel)]="configuration.hotfix"
            /></label>
            <label class="field"
              ><span class="field-label">Version tag prefix</span
              ><input class="text-input" [(ngModel)]="configuration.versionTag"
            /></label>
          </div>
        } @else {
          <div class="tabs">
            <button
              type="button"
              class="button small"
              [class.primary]="step() === 'start'"
              (click)="step.set('start')"
            >
              Start
            </button>
            <button
              type="button"
              class="button small"
              [class.primary]="step() === 'finish'"
              (click)="step.set('finish')"
            >
              Finish
            </button>
          </div>
          <div class="row">
            <label class="field">
              <span class="field-label">Kind</span>
              <select class="select" [ngModel]="kind()" (ngModelChange)="kind.set($event)">
                <option value="feature">Feature</option>
                <option value="release">Release</option>
                <option value="hotfix">Hotfix</option>
              </select>
            </label>
            <label class="field grow">
              <span class="field-label">Name</span>
              @if (step() === 'finish') {
                <select class="select" [ngModel]="name()" (ngModelChange)="name.set($event)">
                  @for (candidate of candidates(); track candidate) {
                    <option [value]="candidate">{{ candidate }}</option>
                  }
                </select>
              } @else {
                <input
                  class="text-input"
                  [placeholder]="kind() === 'feature' ? 'invoice-export' : '1.4.0'"
                  [ngModel]="name()"
                  (ngModelChange)="name.set($event)"
                  autofocus
                />
              }
            </label>
          </div>
          @if (step() === 'finish') {
            <div class="checks">
              @if (kind() === 'feature') {
                <label
                  ><input
                    type="checkbox"
                    class="checkbox"
                    [ngModel]="rebase()"
                    (ngModelChange)="rebase.set($event)"
                  />
                  Rebase on {{ configuration.development }} first</label
                >
              }
              <label
                ><input
                  type="checkbox"
                  class="checkbox"
                  [ngModel]="squash()"
                  (ngModelChange)="squash.set($event)"
                />
                Squash</label
              >
              <label
                ><input
                  type="checkbox"
                  class="checkbox"
                  [ngModel]="noFastForward()"
                  (ngModelChange)="noFastForward.set($event)"
                />
                No fast-forward</label
              >
              <label
                ><input
                  type="checkbox"
                  class="checkbox"
                  [ngModel]="deleteBranch()"
                  (ngModelChange)="deleteBranch.set($event)"
                />
                Delete the branch</label
              >
              <label
                ><input
                  type="checkbox"
                  class="checkbox"
                  [ngModel]="deleteRemote()"
                  (ngModelChange)="deleteRemote.set($event)"
                />
                Delete it on the remote</label
              >
              <label
                ><input
                  type="checkbox"
                  class="checkbox"
                  [ngModel]="push()"
                  (ngModelChange)="push.set($event)"
                />
                Push when done</label
              >
            </div>
            @if (kind() !== 'feature') {
              <div class="row">
                <label class="field"
                  ><span class="field-label">Tag</span
                  ><input class="text-input" [ngModel]="tag()" (ngModelChange)="tag.set($event)"
                /></label>
                <label class="field grow"
                  ><span class="field-label">Tag message</span
                  ><input
                    class="text-input"
                    [ngModel]="tagMessage()"
                    (ngModelChange)="tagMessage.set($event)"
                /></label>
              </div>
            }
          }
        }
        <app-command-preview [commands]="plan.commands()" />
      }
      <ng-container dialog-footer>
        <span class="footer-note">{{ plan.problem() }}</span>
        <button type="button" class="button" (click)="dialogs.close()">Cancel</button>
        <button type="button" class="button primary" [disabled]="!canRun()" (click)="run()">
          {{ buttonLabel() }}
        </button>
      </ng-container>
    </app-dialog-frame>
  `,
  styles: `
    .grid {
      display: grid;
      grid-template-columns: 1fr 1fr;
      gap: 10px;
    }
    .tabs {
      display: flex;
      gap: 6px;
    }
    .row {
      display: flex;
      gap: 10px;
    }
    .grow {
      flex: 1;
    }
    .checks {
      display: flex;
      flex-wrap: wrap;
      gap: 12px;
    }
    .checks label {
      display: flex;
      align-items: center;
      gap: 6px;
    }
    p {
      margin: 0;
    }
  `,
})
export class GitFlowDialog {
  readonly dialog = input.required<OpenDialog>();
  protected readonly dialogs = inject(DialogStore);
  private readonly operations = inject(OperationsStore);
  private readonly sessions = inject(SessionsStore);
  protected readonly configuration = signal<GitFlowConfiguration | undefined>(undefined);
  protected readonly step = signal<Step>('start');
  protected readonly kind = signal('feature');
  protected readonly name = signal('');
  protected readonly rebase = signal(false);
  protected readonly squash = signal(false);
  protected readonly noFastForward = signal(true);
  protected readonly deleteBranch = signal(true);
  protected readonly deleteRemote = signal(false);
  protected readonly push = signal(false);
  protected readonly tag = signal('');
  protected readonly tagMessage = signal('');

  /** Branches of the chosen kind, for Finish. */
  protected readonly candidates = computed(() => {
    const configuration = this.configuration();
    if (!configuration) return [];
    const prefix =
      this.kind() === 'feature'
        ? configuration.feature
        : this.kind() === 'release'
          ? configuration.release
          : configuration.hotfix;
    return (this.sessions.session(this.dialog().repositoryId).references().references ?? [])
      .filter(
        (reference) => reference.kind === 'local' && prefix && reference.name.startsWith(prefix),
      )
      .map((reference) => reference.name.slice(prefix.length));
  });

  protected readonly plan = plannedCommands(() => this.call(true));

  protected readonly buttonLabel = computed(() => {
    const configuration = this.configuration();
    if (!configuration?.initialized || this.step() === 'initialize') return 'Initialize';
    return `${this.step() === 'start' ? 'Start' : 'Finish'} ${this.kind()}`;
  });

  protected readonly canRun = computed(() => {
    const configuration = this.configuration();
    if (!configuration) return false;
    if (!configuration.initialized || this.step() === 'initialize')
      return !!configuration.production && !!configuration.development;
    return !!this.name().trim();
  });

  constructor() {
    queueMicrotask(async () => {
      const configuration = await GitFlowService.Configuration(this.dialog().repositoryId).catch(
        () => undefined,
      );
      this.configuration.set(configuration);
      const suggestion = this.dialog().data['suggestion'] as GitFlowSuggestion | undefined;
      if (suggestion?.action === 'finish' || suggestion?.action === 'start') {
        this.step.set(suggestion.action);
        this.kind.set(suggestion.kind);
        this.name.set(suggestion.name);
        if (suggestion.kind !== 'feature' && suggestion.name)
          this.tag.set((configuration?.versionTag ?? '') + suggestion.name);
      }
    });
  }

  private call(preview: boolean) {
    const configuration = this.configuration();
    const id = this.dialog().repositoryId;
    if (!configuration) return undefined;
    if (!configuration.initialized || this.step() === 'initialize') {
      return GitFlowService.Initialize(id, configuration, preview);
    }
    if (!this.name().trim()) return undefined;
    if (this.step() === 'start') {
      return GitFlowService.Start(
        id,
        { kind: this.kind(), name: this.name().trim(), base: '' },
        preview,
      );
    }
    return GitFlowService.Finish(
      id,
      {
        kind: this.kind(),
        name: this.name().trim(),
        rebase: this.rebase(),
        squash: this.squash(),
        noFastForward: this.noFastForward(),
        deleteBranch: this.deleteBranch(),
        deleteRemote: this.deleteRemote(),
        tag: this.kind() === 'feature' ? '' : this.tag().trim(),
        tagMessage: this.tagMessage(),
        push: this.push(),
        remote: '',
      },
      preview,
    );
  }

  protected async run(): Promise<void> {
    const call = this.call(false);
    if (!call) return;
    this.dialogs.close();
    await this.operations.runOutcome(this.buttonLabel(), () => call);
    void this.sessions.session(this.dialog().repositoryId).refreshGitFlow();
  }
}
