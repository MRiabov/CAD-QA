import { afterEach, describe, expect, it } from "vite-plus/test";
import { renderToStaticMarkup } from "react-dom/server";
import { themes } from "prism-react-renderer";
import { PromptCode } from "./PromptCode";
import { codeThemes, useColorScheme } from "./theme";

function stubWindowScheme(dark: boolean): void {
  const media = {
    matches: dark,
    addEventListener: () => {},
    removeEventListener: () => {},
  };
  Object.defineProperty(globalThis, "window", {
    configurable: true,
    value: { matchMedia: () => media },
  });
}

afterEach(() => {
  Reflect.deleteProperty(globalThis, "window");
});

function SchemeProbe() {
  return <span>{useColorScheme()}</span>;
}

describe("color scheme", () => {
  it("defaults to light when the environment cannot report a preference", () => {
    expect(renderToStaticMarkup(<SchemeProbe />)).toContain("light");
  });

  it("reads a dark preference", () => {
    stubWindowScheme(true);
    expect(renderToStaticMarkup(<SchemeProbe />)).toContain("dark");
  });
});

describe("code themes", () => {
  it("keeps the light program theme", () => {
    expect(codeThemes("light").program.plain.color).toBe(themes.vsLight.plain.color ?? "#000000");
  });

  it("paints plain dark runs in the VS Code default foreground", () => {
    expect(codeThemes("dark").program.plain.color).toBe("#d4d4d4");
  });

  it("colours Markdown markers for both modes", () => {
    const light = codeThemes("light").markdown.styles;
    const dark = codeThemes("dark").markdown.styles;
    expect(light).toContainEqual({ types: ["list", "punctuation"], style: { color: "#0451a5" } });
    expect(dark).toContainEqual({ types: ["list", "punctuation"], style: { color: "#4daafc" } });
  });
});

describe("PromptCode", () => {
  const PROMPT = "Write a program.\n\n```python\nx = 1\n```";

  it("renders a dark program fence under a dark preference", () => {
    stubWindowScheme(true);
    const html = renderToStaticMarkup(<PromptCode prompt={PROMPT} />);
    expect(html).toContain("rgb(181, 206, 168)");
  });

  it("renders a light program fence under a light preference", () => {
    stubWindowScheme(false);
    const html = renderToStaticMarkup(<PromptCode prompt={PROMPT} />);
    expect(html).toContain("rgb(9, 134, 88)");
  });
});
