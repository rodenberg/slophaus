/** Causes the backend reports through typed failures. */
export type FailureKind =
  | 'notFound'
  | 'invalidInput'
  | 'conflict'
  | 'executableMissing'
  | 'gitFailed'
  | 'unmergedBranch'
  | 'inUse'
  | 'needsAdministrator'
  | 'denied'
  | 'gitMissing'
  | 'gitTooOld'
  | 'notARepository'
  | 'repositoryMissing'
  | 'authenticationFailed'
  | 'hostUnreachable'
  | 'pushRejected'
  | 'protectedBranch'
  | 'wouldOverwrite'
  | 'conflicts'
  | 'sequenceInProgress'
  | 'hookFailed'
  | 'indexLocked'
  | 'unbornBranch'
  | 'detachedHead'
  | 'cancelled'
  | 'timedOut'
  | 'unknown';

/** A failure readable by the interface. */
export interface Failure {
  kind: FailureKind;
  message: string;
  /** What git printed, for the Details view. */
  details?: string;
}

/**
 * Reads the failure out of a rejected binding call. Typed failures arrive as
 * JSON in the error message; anything else becomes an unknown failure.
 */
export function readFailure(error: unknown): Failure {
  const message = error instanceof Error ? error.message : String(error);
  try {
    const parsed = JSON.parse(message) as Partial<Failure>;
    if (typeof parsed.message === 'string' && typeof parsed.kind === 'string') {
      return {
        kind: parsed.kind as FailureKind,
        message: parsed.message,
        details: typeof parsed.details === 'string' ? parsed.details : undefined,
      };
    }
  } catch {
    // Not a typed failure.
  }
  return { kind: 'unknown', message };
}
