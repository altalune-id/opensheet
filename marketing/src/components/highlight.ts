export type Lang = "bash" | "json" | "text";
export type TokenKind = "key" | "str" | "url" | "muted" | "plain";
export interface Token {
  text: string;
  kind: TokenKind;
}

type Rule = [RegExp, (match: string) => TokenKind];

const isUrl = (s: string) => /^["']?(https?:\/\/|\$BASE)/.test(s);

const rules: Record<Lang, Rule[]> = {
  bash: [
    [/^\s+/, () => "plain"],
    [/^-{1,2}[A-Za-z][\w-]*/, () => "key"],
    [/^"[^"]*"|^'[^']*'/, (m) => (isUrl(m) ? "url" : "str")],
    [/^\\/, () => "muted"],
    [/^[^\s"'\\]+/, () => "plain"],
  ],
  json: [
    [/^\s+/, () => "plain"],
    [/^"(?:[^"\\]|\\.)*"(?=\s*:)/, () => "key"],
    [/^"(?:[^"\\]|\\.)*"/, (m) => (isUrl(m) ? "url" : "str")],
    [/^-?\d+(?:\.\d+)?|^true|^false|^null/, () => "url"],
    [/^[{}[\],:]/, () => "muted"],
  ],
  text: [
    [/^>/, () => "muted"],
    [/^[a-z]+_[a-z_]+|^status(?=:)/, () => "key"],
    [/^"(?:[^"\\]|\\.)*"/, () => "str"],
    [/^[{}:,]/, () => "muted"],
    [/^[^>"{}:,a-z]+|^[a-z]+/, () => "plain"],
  ],
};

function tokenize(line: string, lang: Lang): Token[] {
  const tokens: Token[] = [];
  let rest = line;
  while (rest) {
    const rule = rules[lang].find(([re]) => re.test(rest));
    const text = rule ? rest.match(rule[0])![0] : rest[0]!;
    const kind = rule ? rule[1](text) : "plain";
    const last = tokens.at(-1);
    if (last && last.kind === kind) last.text += text;
    else tokens.push({ text, kind });
    rest = rest.slice(text.length);
  }
  return tokens;
}

export function highlight(code: string, lang: Lang): Token[][] {
  return code.split("\n").map((line) => tokenize(line, lang));
}
