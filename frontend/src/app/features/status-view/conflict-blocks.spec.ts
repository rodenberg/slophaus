import { parseConflicts, resolveBlock, writeBlocks } from './conflict-blocks';

const FILE = [
  'top',
  '<<<<<<< HEAD',
  'ours',
  '||||||| base',
  'before',
  '=======',
  'theirs',
  '>>>>>>> topic',
  'end',
  '',
];

describe.each([
  ['LF', '\n'],
  ['CRLF', '\r\n'],
])('conflict blocks of a %s file', (_name, newline) => {
  const content = FILE.join(newline);
  const text = (...lines: string[]) => lines.join(newline);

  it('writes an unresolved file back as it was', () => {
    expect(writeBlocks(parseConflicts(content))).toBe(content);
  });

  it.each([
    ['ours', text('top', 'ours', 'end', '')],
    ['theirs', text('top', 'theirs', 'end', '')],
    ['both', text('top', 'ours', 'theirs', 'end', '')],
    ['bothTheirsFirst', text('top', 'theirs', 'ours', 'end', '')],
  ] as const)('takes %s', (choice, expected) => {
    expect(writeBlocks(resolveBlock(parseConflicts(content), 1, choice))).toBe(expected);
  });

  it('keeps every line of a block that is never closed', () => {
    const open = FILE.slice(0, 7).join(newline);
    expect(writeBlocks(parseConflicts(open))).toBe(open);
  });

  it('keeps a line of seven equals signs inside a side', () => {
    const heading = text('<<<<<<< a', 'x', '=======', 'Title', '=======', '>>>>>>> b', '');
    expect(writeBlocks(resolveBlock(parseConflicts(heading), 0, 'theirs'))).toBe(
      text('Title', '=======', ''),
    );
  });
});
