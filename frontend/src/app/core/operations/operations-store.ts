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
  /** The full output behind a failure, shown by the Details button. */
  details?: string;
  /** How many times the same notice came in a row, shown as "×3". */
  count: number;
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
  /** The notice whose details are open in a dialog. */
  readonly detailsShown = signal<Notice | undefined>(undefined);
  private nextNotice = 1;
  private readonly timers = new Map<number, ReturnType<typeof setTimeout>>();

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
    this.notify('error', title, failure.message, { details: failure.details });
  }

  notify(
    tone: Notice['tone'],
    title: string,
    message: string,
    extra: Partial<Pick<Notice, 'action' | 'repositoryId' | 'details'>> = {},
  ): void {
    // The same notice again while it is still on screen (a push clicked
    // three times) counts up on the first one instead of stacking.
    const repeated = this.toasts().find(
      (toast) =>
        toast.tone === tone &&
        toast.title === title &&
        toast.message === message &&
        !toast.action &&
        !extra.action,
    );
    if (repeated) {
      const updated: Notice = { ...repeated, ...extra, count: repeated.count + 1, at: Date.now() };
      this.toasts.update((toasts) =>
        toasts.map((toast) => (toast.id === updated.id ? updated : toast)),
      );
      this.notices.update((notices) => [
        updated,
        ...notices.filter((notice) => notice.id !== updated.id),
      ]);
      this.scheduleDismiss(updated);
      return;
    }
    const notice: Notice = {
      id: this.nextNotice++,
      tone,
      title,
      message,
      at: Date.now(),
      count: 1,
      ...extra,
    };
    this.toasts.update((toasts) => [...toasts, notice]);
    this.notices.update((notices) => [notice, ...notices].slice(0, KEPT_NOTICES));
    this.scheduleDismiss(notice);
  }

  dismiss(id: number): void {
    clearTimeout(this.timers.get(id));
    this.timers.delete(id);
    this.toasts.update((toasts) => toasts.filter((toast) => toast.id !== id));
  }

  showDetails(notice: Notice): void {
    this.dismiss(notice.id);
    this.detailsShown.set(notice);
  }

  private scheduleDismiss(notice: Notice): void {
    clearTimeout(this.timers.get(notice.id));
    this.timers.set(
      notice.id,
      setTimeout(
        () => this.dismiss(notice.id),
        notice.tone === 'error' ? TOAST_DURATION * 2 : TOAST_DURATION,
      ),
    );
  }

  forRepository(repositoryId: string): RunningOperation | undefined {
    return this.running().find((operation) => operation.repositoryId === repositoryId);
  }
}
