import { describe, expect, it } from 'vitest';
import { layOutGraph } from './commit-graph';

describe('layOutGraph', () => {
  it('keeps a straight history in one lane', () => {
    const rows = layOutGraph([
      { hash: 'c', parents: ['b'] },
      { hash: 'b', parents: ['a'] },
      { hash: 'a', parents: [] },
    ]);
    expect(rows.map((row) => row.lane)).toEqual([0, 0, 0]);
    expect(rows[0].edges).toEqual([{ from: 0, to: 0, kind: 'out', color: 0 }]);
    expect(rows[2].edges).toEqual([{ from: 0, to: 0, kind: 'in', color: 0 }]);
  });

  it('opens a lane for a branch and joins it at their common parent', () => {
    const rows = layOutGraph([
      { hash: 'feature', parents: ['root'] },
      { hash: 'base', parents: ['root'] },
      { hash: 'root', parents: [] },
    ]);
    expect(rows.map((row) => row.lane)).toEqual([0, 1, 0]);
    expect(rows[1].edges).toContainEqual({
      from: 0,
      to: 0,
      kind: 'through',
      color: 0,
    });
    // The base joins the lane of the feature as soon as they share a parent.
    expect(rows[1].edges).toContainEqual({
      from: 1,
      to: 0,
      kind: 'out',
      color: 0,
    });
    expect(rows[2].edges).toEqual([{ from: 0, to: 0, kind: 'in', color: 0 }]);
  });

  it('draws a merge to each of its parents', () => {
    const rows = layOutGraph([
      { hash: 'merge', parents: ['main', 'topic'] },
      { hash: 'topic', parents: ['root'] },
      { hash: 'main', parents: ['root'] },
      { hash: 'root', parents: [] },
    ]);
    expect(rows[0].edges).toEqual([
      { from: 0, to: 0, kind: 'out', color: 0 },
      { from: 0, to: 1, kind: 'out', color: 1 },
    ]);
    expect(rows.map((row) => row.lane)).toEqual([0, 1, 0, 0]);
    expect(Math.max(...rows.map((row) => row.width))).toBe(2);
  });
});
