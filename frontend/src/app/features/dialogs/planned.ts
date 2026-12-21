import { effect, signal, type Signal } from '@angular/core';
import type { Outcome, PlannedCommand } from '@backend/domain';
import { readFailure } from '@core/runtime/failure';

const PREVIEW_DELAY = 150;

/**
 * Keeps a dialog's "What will run" box current: it asks the backend for the
 * planned commands of the options, with preview set, whenever they change.
 * The preview and the run come from the same backend method.
 */
export function plannedCommands(plan: () => Promise<Outcome> | undefined): {
  commands: Signal<PlannedCommand[]>;
  problem: Signal<string>;
} {
  const commands = signal<PlannedCommand[]>([]);
  const problem = signal('');
  let timer: ReturnType<typeof setTimeout> | undefined;
  effect(() => {
    const call = plan();
    clearTimeout(timer);
    if (!call) {
      commands.set([]);
      return;
    }
    timer = setTimeout(() => {
      call
        .then((outcome) => {
          commands.set(outcome.planned ?? []);
          problem.set('');
        })
        .catch((error) => {
          commands.set([]);
          problem.set(readFailure(error).message);
        });
    }, PREVIEW_DELAY);
  });
  return { commands, problem };
}
