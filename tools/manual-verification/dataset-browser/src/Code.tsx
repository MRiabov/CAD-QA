import { Highlight } from "prism-react-renderer";
import type { Language } from "prism-react-renderer";
import { codeThemes, useColorScheme } from "./theme";

export function lineClass(
  tokenLine: string | undefined,
  numbered: boolean,
  cited: boolean,
): string {
  return [tokenLine, numbered ? "numbered-line" : null, cited ? "cited-line" : null]
    .filter(Boolean)
    .join(" ");
}

export function Code({
  code,
  language,
  numbered = false,
  highlightedLines = [],
}: {
  code: string;
  language: Language;
  numbered?: boolean;
  highlightedLines?: number[];
}) {
  const highlighted = new Set(highlightedLines);
  const theme = codeThemes(useColorScheme()).program;
  return (
    <Highlight theme={theme} code={code.trimEnd()} language={language}>
      {({ tokens, getLineProps, getTokenProps }) => (
        <pre className="code">
          {tokens.map((line, index) => {
            const lineNumber = index + 1;
            const lineProps = getLineProps({ line });
            const spans = line.map((token, tokenIndex) => (
              <span {...getTokenProps({ token })} key={tokenIndex} />
            ));
            return (
              <div
                {...lineProps}
                className={lineClass(lineProps.className, numbered, highlighted.has(lineNumber))}
                key={index}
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
        </pre>
      )}
    </Highlight>
  );
}
