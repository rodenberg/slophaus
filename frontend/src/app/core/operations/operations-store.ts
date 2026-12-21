import { Injectable, signal } from '@angular/core';
import type {
  OperationFinishedEvent,
  OperationProgressEvent,
  OperationStartedEvent,
  Outcome,
} from '@backend/domain';
import { readFailure, type Failure } from '@core/runtime/failure';
import { onRuntimeEvent } from '@core/runtime/runtime-events';

/** A running operation as the status bar shows it. */
export interface RunningOperation {
  id: string;
  repositoryId: string;
  title: string;
  phase: string;
  percent: number;
  detail: string;
}

/** A message shown in the toast stack and kept in the bell's list. */
export interface Notice {
  id: number;
  tone: 'info' | 'success' | 'error';
  title: string;
  message: string;
  at: number;
  /** Shown as a button for a few seconds, such as Undo. */
  action?: { label: string; run: () => void };
  repositoryId?: string;
}

const TOAST_DURATION = 6000;
const LONG_OPERATION = 2000;
const KEPT_NOTICES = 50;

/**
 * Follows the operations the backend runs, and turns their results and
 * failures into toasts. Every write call of the interface goes through
 * `run`, so a failure is always shown, never swallowed.
 */
@Injectable({ providedIn: 'root' })
export class OperationsStore {
  readonly running = signal<RunningOperation[]>([]);
  readonly toasts = signal<Notice[]>([]);
  readonly notices = signal<Notice[]>([]);
  readonly unreadFailure = signal(false);
  private nextNotice = 1;

  constructor() {
    onRuntimeEvent<OperationStartedEvent>('operation:started', (event) => {
      this.running.update((running) => [
        ...running,
        {
          id: event.operationId,
          repositoryId: event.repositoryId,
          title: event.title,
          phase: '',
          percent: 0,
          detail: '',
        },
      ]);
    });
    onRuntimeEvent<OperationProgressEvent>('operation:progress', (event) => {
      this.running.update((running) =>
        running.map((operation) =>
          operation.id === event.operationId
            ? {
                ...operation,
                phase: event.phase,
                percent: event.percent,
                detail: event.detail,
              }
            : operation,
        ),
      );
    });
    onRuntimeEvent<OperationFinishedEvent>('operation:finished', (event) => {
      this.running.update((running) =>
        running.filter((operation) => operation.id !== event.operationId),
      );
      if (event.result === 'succeeded' && event.milliseconds > LONG_OPERATION) {
        this.notify('success', event.title, 'Done.', {
          repositoryId: event.repositoryId,
        });
      }
    });
  }

  /**
   * Runs a backend call, shows its failure as a toast and returns its value,
   * or undefined when it failed.
   */
  async run<T>(title: string, call: () => Promise<T>): Promise<T | undefined> {
    try {
      return await call();
    } catch (error) {
      this.fail(title, readFailure(error));
      return undefined;
    }
  }

  /** Same as run, for calls that return an outcome. */
  async runOutcome(title: string, call: () => Promise<Outcome>): Promise<Outcome | undefined> {
    return this.run(title, call);
  }

  fail(title: string, failure: Failure): void {
    if (failure.kind === 'cancelled') {
      return;
    }
    this.unreadFailure.set(true);
    this.notify('error', title, failure.message);
  }

  notify(
    tone: Notice['tone'],
    title: string,
    message: string,
    extra: Partial<Pick<Notice, 'action' | 'repositoryId'>> = {},
  ): void {
    const notice: Notice = {
      id: this.nextNotice++,
      tone,
      title,
      message,
      at: Date.now(),
      ...extra,
    };
    this.toasts.update((toasts) => [...toasts, notice]);
    this.notices.update((notices) => [notice, ...notices].slice(0, KEPT_NOTICES));
    setTimeout(
      () => this.dismiss(notice.id),
      tone === 'error' ? TOAST_DURATION * 2 : TOAST_DURATION,
    );
  }

  dismiss(id: number): void {
    this.toasts.update((toasts) => toasts.filter((toast) => toast.id !== id));
  }

  forRepository(repositoryId: string): RunningOperation | undefined {
    return this.running().find((operation) => operation.repositoryId === repositoryId);
  }
}
