import { Highlight } from "prism-react-renderer";
import type { Language, PrismTheme } from "prism-react-renderer";
import { lineClass } from "./Code";
import { codeThemes, useColorScheme } from "./theme";

type Part =
  | { kind: "prose"; text: string }
  | { kind: "fence"; text: string }
  | { kind: "code"; text: string; language: Language };

// The prompt is Markdown with a Python program in a fence. Highlighting the
// whole block as Markdown leaves the fenced content as one flat token, so split
// the fence out and give its body the same `python` grammar the Program panel
// uses. Fence lines stay as source, only coloured.
function splitPrompt(prompt: string): Part[] {
  const parts: Part[] = [];
  let prose: string[] = [];
  let fence: { language: Language; lines: string[] } | null = null;
  const flushProse = () => {
    if (prose.length > 0) {
      parts.push({ kind: "prose", text: prose.join("\n") });
      prose = [];
    }
  };
  for (const line of prompt.split("\n")) {
    const marker = /^```([\w-]*)\s*$/.exec(line);
    if (fence === null && marker !== null) {
      flushProse();
      parts.push({ kind: "fence", text: line });
      fence = { language: marker[1] === "python" ? "python" : "markup", lines: [] };
    } else if (fence !== null && marker !== null) {
      parts.push({ kind: "code", text: fence.lines.join("\n"), language: fence.language });
      fence = null;
      parts.push({ kind: "fence", text: line });
    } else if (fence !== null) {
      fence.lines.push(line);
    } else {
      prose.push(line);
    }
  }
  if (fence !== null) {
    parts.push({ kind: "code", text: fence.lines.join("\n"), language: fence.language });
  }
  flushProse();
  return parts;
}

function Tokens({
  code,
  language,
  theme,
  numbered = false,
  highlightedLines = [],
}: {
  code: string;
  language: Language;
  theme: PrismTheme;
  numbered?: boolean;
  highlightedLines?: number[];
}) {
  const highlighted = new Set(highlightedLines);
  return (
    <Highlight theme={theme} code={code} language={language}>
      {({ tokens, getLineProps, getTokenProps }) => (
        <>
          {tokens.map((line, lineIndex) => {
            const lineNumber = lineIndex + 1;
            const lineProps = getLineProps({ line });
            const spans = line.map((token, tokenIndex) => (
              <span {...getTokenProps({ token })} key={tokenIndex} />
            ));
            return (
              <div
                {...lineProps}
                className={lineClass(lineProps.className, numbered, highlighted.has(lineNumber))}
                key={lineIndex}
              >
                {numbered ? (
                  <span className="line-number" aria-hidden="true">
                    {lineNumber}
                  </span>
                ) : null}
                {numbered ? <span className="line-code">{spans}</span> : spans}
              </div>
            );
          })}
        </>
      )}
    </Highlight>
  );
}

export function PromptCode({
  prompt,
  numbered = false,
  highlightedLines = [],
}: {
  prompt: string;
  numbered?: boolean;
  highlightedLines?: number[];
}) {
  const theme = codeThemes(useColorScheme());
  return (
    <pre className="code">
      {splitPrompt(prompt).map((part, index) => {
        if (part.kind === "fence") {
          return (
            <div className="token-line" key={index}>
              <span className="prompt-fence">{part.text}</span>
            </div>
          );
        }
        return (
          <Tokens
            code={part.text}
            language={part.kind === "code" ? part.language : "markdown"}
            theme={part.kind === "code" ? theme.program : theme.markdown}
            numbered={part.kind === "code" && numbered}
            highlightedLines={part.kind === "code" ? highlightedLines : []}
            key={index}
          />
        );
      })}
    </pre>
  );
}
