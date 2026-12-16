// terminal-log.ts 解析发布日志中的 ANSI 颜色与回车覆盖行。

export type TerminalLogStyle = {
  color?: string;
  bold?: boolean;
  dim?: boolean;
  italic?: boolean;
  underline?: boolean;
};

export type TerminalLogToken = {
  text: string;
  style: TerminalLogStyle;
};

export type TerminalLogLine = TerminalLogToken[];

const foregroundColors: Record<number, string> = {
  30: 'var(--ns-ansi-black)',
  31: 'var(--ns-ansi-red)',
  32: 'var(--ns-ansi-green)',
  33: 'var(--ns-ansi-yellow)',
  34: 'var(--ns-ansi-blue)',
  35: 'var(--ns-ansi-magenta)',
  36: 'var(--ns-ansi-cyan)',
  37: 'var(--ns-ansi-white)',
  90: 'var(--ns-ansi-bright-black)',
  91: 'var(--ns-ansi-bright-red)',
  92: 'var(--ns-ansi-bright-green)',
  93: 'var(--ns-ansi-bright-yellow)',
  94: 'var(--ns-ansi-bright-blue)',
  95: 'var(--ns-ansi-bright-magenta)',
  96: 'var(--ns-ansi-bright-cyan)',
  97: 'var(--ns-ansi-bright-white)',
};

// parseTerminalLog 将终端输出解析为按行分组的文本与样式片段。
export function parseTerminalLog(text: string): TerminalLogLine[] {
  const lines: TerminalLogLine[] = [];
  let line: TerminalLogLine = [];
  let style: TerminalLogStyle = {};
  let buffer = '';
  let resetPending = false;
  let index = 0;

  const flushText = () => {
    if (!buffer) return;
    line.push({ text: buffer, style: { ...style } });
    buffer = '';
  };

  const flushLine = () => {
    flushText();
    lines.push(line);
    line = [];
    resetPending = false;
  };

  while (index < text.length) {
    const character = text[index];
    if (character === '\x1b') {
      flushText();
      index = consumeAnsi(text, index, params => {
        style = applySgr(style, params);
      });
      continue;
    }
    if (character === '\r') {
      if (text[index + 1] === '\n') {
        flushLine();
        index += 2;
        continue;
      }
      resetPending = true;
      index += 1;
      continue;
    }
    if (character === '\n') {
      flushLine();
      index += 1;
      continue;
    }
    if (character === '\b') {
      index += 1;
      continue;
    }
    if (character === '\t' || (character >= ' ' && character !== '\x7f')) {
      if (resetPending) {
        line = [];
        buffer = '';
        resetPending = false;
      }
      buffer += character;
    }
    index += 1;
  }

  flushLine();
  return lines;
}

function consumeAnsi(text: string, start: number, onSgr: (params: string) => void): number {
  if (start + 1 >= text.length) return start + 1;
  if (text[start + 1] === '[') {
    let end = start + 2;
    while (end < text.length) {
      const code = text.charCodeAt(end);
      if (code >= 0x40 && code <= 0x7e) break;
      end += 1;
    }
    if (end >= text.length) return text.length;
    if (text[end] === 'm') {
      onSgr(text.slice(start + 2, end));
    }
    return end + 1;
  }
  if (text[start + 1] === ']') {
    let end = start + 2;
    while (end < text.length) {
      if (text[end] === '\x07') return end + 1;
      if (text[end] === '\x1b' && text[end + 1] === '\\') return end + 2;
      end += 1;
    }
    return text.length;
  }
  return start + 2;
}

function applySgr(base: TerminalLogStyle, raw: string): TerminalLogStyle {
  const params =
    raw === '' ? [0] : raw.split(';').map(value => (value === '' ? 0 : Number.parseInt(value, 10)));
  let style: TerminalLogStyle = { ...base };
  for (let index = 0; index < params.length; index += 1) {
    const code = params[index];
    if (!Number.isFinite(code)) continue;
    if (code === 38 || code === 48) {
      const mode = params[index + 1];
      index += mode === 5 ? 2 : mode === 2 ? 4 : 1;
      continue;
    }
    switch (code) {
      case 0:
        style = {};
        break;
      case 1:
        style.bold = true;
        break;
      case 2:
        style.dim = true;
        break;
      case 3:
        style.italic = true;
        break;
      case 4:
        style.underline = true;
        break;
      case 22:
        style.bold = false;
        style.dim = false;
        break;
      case 23:
        style.italic = false;
        break;
      case 24:
        style.underline = false;
        break;
      case 39:
        delete style.color;
        break;
      default: {
        const color = foregroundColors[code];
        if (color) style.color = color;
      }
    }
  }
  return style;
}
