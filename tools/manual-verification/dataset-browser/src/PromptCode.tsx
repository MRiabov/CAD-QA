import { Highlight, themes } from "prism-react-renderer";
import type { Language, PrismTheme } from "prism-react-renderer";

// The VS Code Light theme, extended with the Markdown tokens Prism emits. The
// bundled theme leaves Markdown's own tokens the plain colour, so fences and
// list markers would disappear into the text.
const markdownTheme: PrismTheme = {
  plain: themes.vsLight.plain,
  styles: [
    ...themes.vsLight.styles,
    { types: ["title"], style: { color: "#800000", fontWeight: "bold" } },
    { types: ["bold"], style: { fontWeight: "bold" } },
    { types: ["italic"], style: { fontStyle: "italic" } },
    { types: ["code", "code-block"], style: { color: "#a31515" } },
    { types: ["list", "punctuation"], style: { color: "#0451a5" } },
    { types: ["url", "link"], style: { color: "#0451a5" } },
  ],
};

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
}: {
  code: string;
  language: Language;
  theme: PrismTheme;
}) {
  return (
    <Highlight theme={theme} code={code} language={language}>
      {({ tokens, getLineProps, getTokenProps }) => (
        <>
          {tokens.map((line, lineIndex) => (
            <div {...getLineProps({ line })} key={lineIndex}>
              {line.map((token, tokenIndex) => (
                <span {...getTokenProps({ token })} key={tokenIndex} />
              ))}
            </div>
          ))}
        </>
      )}
    </Highlight>
  );
}

export function PromptCode({ prompt }: { prompt: string }) {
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
            theme={part.kind === "code" ? themes.vsLight : markdownTheme}
            key={index}
          />
        );
      })}
    </pre>
  );
}
