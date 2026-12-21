/** A piece of commit text: plain, or a link to an issue tracker. */
export interface TextPiece {
  text: string;
  url?: string;
}

/**
 * Turns issue keys in a commit message into links, using the repository's
 * link patterns: a regular expression and a URL where $0, $1... are the
 * match and its groups (section 6.30, issue links).
 */
export function linkify(text: string, patterns: { pattern: string; url: string }[]): TextPiece[] {
  let pieces: TextPiece[] = [{ text }];
  for (const { pattern, url } of patterns) {
    let expression: RegExp;
    try {
      expression = new RegExp(pattern, 'g');
    } catch {
      continue;
    }
    pieces = pieces.flatMap((piece) => {
      if (piece.url) {
        return [piece];
      }
      const result: TextPiece[] = [];
      let last = 0;
      for (const match of piece.text.matchAll(expression)) {
        const index = match.index ?? 0;
        if (index > last) {
          result.push({ text: piece.text.slice(last, index) });
        }
        const link = url.replace(/\$(\d)/g, (_, group: string) => match[Number(group)] ?? '');
        result.push({ text: match[0], url: link });
        last = index + match[0].length;
      }
      if (last < piece.text.length) {
        result.push({ text: piece.text.slice(last) });
      }
      return result;
    });
  }
  return pieces;
}
