import { Component, inject } from '@angular/core';
import { DialogStore } from '@core/dialogs/dialog-store';
import { DialogFrame } from '@shared/dialog-frame';
import {
  CheckoutDialog,
  DeleteBranchDialog,
  NewBranchDialog,
  RenameBranchDialog,
  TagDialog,
} from './branch-dialogs';
import { DiscardDialog, PatchDialog, StashDialog } from './change-dialogs';
import { GitFlowDialog } from './gitflow-dialog';
import {
  InteractiveRebaseDialog,
  MergeDialog,
  PickDialog,
  RebaseDialog,
  ResetDialog,
} from './integration-dialogs';
import {
  AddRemoteDialog,
  AddWorktreeDialog,
  RepositorySettingsDialog,
} from './repository-settings';
import { CloneDialog, CreateRepositoryDialog, ScanDialog } from './repository-dialogs';
import { FetchDialog, PullDialog, PushDialog } from './sync-dialogs';

/** Shows the open dialog of section 7.25. */
@Component({
  selector: 'app-dialog-host',
  imports: [
    CloneDialog,
    CreateRepositoryDialog,
    ScanDialog,
    NewBranchDialog,
    DeleteBranchDialog,
    RenameBranchDialog,
    CheckoutDialog,
    TagDialog,
    MergeDialog,
    RebaseDialog,
    InteractiveRebaseDialog,
    PickDialog,
    ResetDialog,
    PullDialog,
    PushDialog,
    FetchDialog,
    StashDialog,
    DiscardDialog,
    PatchDialog,
    GitFlowDialog,
    RepositorySettingsDialog,
    AddRemoteDialog,
    AddWorktreeDialog,
    DialogFrame,
  ],
  template: `
    @if (dialogs.open(); as dialog) {
      @switch (dialog.kind) {
        @case ('clone') {
          <app-clone-dialog />
        }
        @case ('createRepository') {
          <app-create-repository-dialog />
        }
        @case ('scanFolder') {
          <app-scan-dialog />
        }
        @case ('newBranch') {
          <app-new-branch-dialog [dialog]="dialog" />
        }
        @case ('deleteBranch') {
          <app-delete-branch-dialog [dialog]="dialog" />
        }
        @case ('renameBranch') {
          <app-rename-branch-dialog [dialog]="dialog" />
        }
        @case ('checkout') {
          <app-checkout-dialog [dialog]="dialog" />
        }
        @case ('tag') {
          <app-tag-dialog [dialog]="dialog" />
        }
        @case ('merge') {
          <app-merge-dialog [dialog]="dialog" />
        }
        @case ('rebase') {
          <app-rebase-dialog [dialog]="dialog" />
        }
        @case ('interactiveRebase') {
          <app-interactive-rebase-dialog [dialog]="dialog" />
        }
        @case ('pick') {
          <app-pick-dialog [dialog]="dialog" />
        }
        @case ('reset') {
          <app-reset-dialog [dialog]="dialog" />
        }
        @case ('pull') {
          <app-pull-dialog [dialog]="dialog" />
        }
        @case ('push') {
          <app-push-dialog [dialog]="dialog" />
        }
        @case ('fetch') {
          <app-fetch-dialog [dialog]="dialog" />
        }
        @case ('stash') {
          <app-stash-dialog [dialog]="dialog" />
        }
        @case ('discard') {
          <app-discard-dialog [dialog]="dialog" />
        }
        @case ('patch') {
          <app-patch-dialog [dialog]="dialog" />
        }
        @case ('gitFlow') {
          <app-gitflow-dialog [dialog]="dialog" />
        }
        @case ('repositorySettings') {
          <app-repository-settings [dialog]="dialog" />
        }
        @case ('addRemote') {
          <app-add-remote-dialog [dialog]="dialog" />
        }
        @case ('addWorktree') {
          <app-add-worktree-dialog [dialog]="dialog" />
        }
        @case ('actionOutput') {
          <app-dialog-frame
            [title]="'' + dialog.data['title']"
            [subtitle]="'Exit code ' + dialog.data['exitCode']"
            [width]="680"
            (closed)="dialogs.close()"
          >
            <pre>{{ dialog.data['output'] || 'No output.' }}</pre>
            <ng-container dialog-footer
              ><button type="button" class="button primary" (click)="dialogs.close()">
                Close
              </button></ng-container
            >
          </app-dialog-frame>
        }
      }
    }
  `,
  styles: `
    pre {
      max-height: 50vh;
      margin: 0;
      overflow: auto;
      font-family: var(--font-mono);
      font-size: var(--text-sm);
      white-space: pre-wrap;
      user-select: text;
    }
  `,
})
export class DialogHost {
  protected readonly dialogs = inject(DialogStore);
}
