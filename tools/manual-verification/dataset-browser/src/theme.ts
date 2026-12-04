import { useEffect, useState } from "react";
import { themes } from "prism-react-renderer";
import type { PrismTheme } from "prism-react-renderer";

//: The reviewer's own OS preference decides the palette. The stylesheet carries
//: both palettes as CSS custom properties, so the DOM and the 3D scene read one
//: source; the code panels and the scene pick the same mode through this hook.
export type ColorScheme = "light" | "dark";

const DARK_QUERY = "(prefers-color-scheme: dark)";

function readScheme(): ColorScheme {
  if (typeof window === "undefined" || typeof window.matchMedia !== "function") {
    return "light";
  }
  return window.matchMedia(DARK_QUERY).matches ? "dark" : "light";
}

export function useColorScheme(): ColorScheme {
  const [scheme, setScheme] = useState<ColorScheme>(readScheme);

  useEffect(() => {
    if (typeof window.matchMedia !== "function") return;
    const media = window.matchMedia(DARK_QUERY);
    const onChange = () => setScheme(media.matches ? "dark" : "light");
    // The query can flip between the first render and this effect.
    onChange();
    media.addEventListener("change", onChange);
    return () => media.removeEventListener("change", onChange);
  }, []);

  return scheme;
}

//: A custom property, with the light value as the fallback so a browser that
//: does not resolve custom properties still draws a readable scene.
export function cssColor(name: string, fallback: string): string {
  if (typeof window === "undefined") return fallback;
  const value = getComputedStyle(document.documentElement).getPropertyValue(name).trim();
  return value === "" ? fallback : value;
}

//: The Markdown tokens the bundled themes leave plain, so a fence, a list
//: marker, or a link never disappears into the prose colour of either mode.
const markdownExtensions: Record<ColorScheme, PrismTheme["styles"]> = {
  light: [
    { types: ["title"], style: { color: "#800000", fontWeight: "bold" } },
    { types: ["bold"], style: { fontWeight: "bold" } },
    { types: ["italic"], style: { fontStyle: "italic" } },
    { types: ["code", "code-block"], style: { color: "#a31515" } },
    { types: ["list", "punctuation"], style: { color: "#0451a5" } },
    { types: ["url", "link"], style: { color: "#0451a5" } },
  ],
  dark: [
    { types: ["title"], style: { color: "#d7ba7d", fontWeight: "bold" } },
    { types: ["bold"], style: { fontWeight: "bold" } },
    { types: ["italic"], style: { fontStyle: "italic" } },
    { types: ["code", "code-block"], style: { color: "#ce9178" } },
    { types: ["list", "punctuation"], style: { color: "#4daafc" } },
    { types: ["url", "link"], style: { color: "#4daafc" } },
  ],
};

export interface CodeThemes {
  program: PrismTheme;
  markdown: PrismTheme;
}

//: The bundled dark theme paints every plain run in its identifier blue, which
//: would tint ordinary source text (and the whole prompt) that hue. The VS Code
//: default foreground keeps unhighlighted text readable in both modes.
const PROGRAM_PLAIN: Record<ColorScheme, string> = {
  light: themes.vsLight.plain.color ?? "#000000",
  dark: "#d4d4d4",
};

const MARKDOWN_PLAIN: Record<ColorScheme, string> = {
  light: themes.vsLight.plain.color ?? "#000000",
  dark: "#e7ebf2",
};

export function codeThemes(scheme: ColorScheme): CodeThemes {
  const base = scheme === "dark" ? themes.vsDark : themes.vsLight;
  const program: PrismTheme = {
    plain: { ...base.plain, color: PROGRAM_PLAIN[scheme] },
    styles: base.styles,
  };
  return {
    program,
    markdown: {
      plain: { ...base.plain, color: MARKDOWN_PLAIN[scheme] },
      styles: [...base.styles, ...markdownExtensions[scheme]],
    },
  };
}
