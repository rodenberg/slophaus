import { inject, Injectable } from '@angular/core';
import type { CustomAction, CustomActionContext } from '@backend/domain';
import { Service as CustomActionsService } from '@backend/features/customactions';
import { DialogStore } from '@core/dialogs/dialog-store';
import { OperationsStore } from '@core/operations/operations-store';

/** A listed custom action, with the questions its script asks. */
export type RunnableAction = CustomAction & {
  questions?: string[] | null;
  approved?: boolean;
};

/**
 * Runs a custom action on a selection: asks its {ask:Label} questions,
 * confirms when the action wants it, and shows the output (section 6.29).
 */
@Injectable({ providedIn: 'root' })
export class CustomActionRunner {
  private readonly dialogs = inject(DialogStore);
  private readonly operations = inject(OperationsStore);

  async run(
    action: RunnableAction,
    selection: Partial<CustomActionContext> & { repositoryId: string },
  ): Promise<void> {
    const answers: Record<string, string> = {};
    for (const question of action.questions ?? []) {
      const answer = await this.dialogs.ask({
        title: action.name,
        label: question,
        value: '',
        confirm: 'Continue',
      });
      if (answer === undefined) return;
      answers[question] = answer;
    }
    if (action.confirm) {
      const confirmed = await this.dialogs.confirm({
        title: `Run ${action.name}?`,
        message: action.script,
        confirm: 'Run',
      });
      if (!confirmed) return;
    }
    const result = await this.operations.run(action.name, () =>
      CustomActionsService.Run(action.id, {
        repositoryId: selection.repositoryId,
        commit: selection.commit ?? '',
        branch: selection.branch ?? '',
        tag: selection.tag ?? '',
        file: selection.file ?? '',
        remote: selection.remote ?? '',
        answers,
      }),
    );
    if (!result) return;
    if (action.output === 'dialog' || result.exitCode !== 0) {
      this.dialogs.show('actionOutput', selection.repositoryId, {
        title: action.name,
        output: result.output,
        exitCode: result.exitCode,
      });
    } else {
      this.operations.notify('success', action.name, 'Done.');
    }
  }
}
