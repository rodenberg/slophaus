import { describe, expect, it } from 'vitest';
import { readFailure } from './failure';

describe('readFailure', () => {
  it('reads a typed failure from the error message', () => {
    const error = new Error(JSON.stringify({ kind: 'notFound', message: 'No such task' }));

    expect(readFailure(error)).toEqual({
      kind: 'notFound',
      message: 'No such task',
    });
  });

  it('keeps a plain message as an unknown failure', () => {
    expect(readFailure(new Error('boom'))).toEqual({
      kind: 'unknown',
      message: 'boom',
    });
  });
});
