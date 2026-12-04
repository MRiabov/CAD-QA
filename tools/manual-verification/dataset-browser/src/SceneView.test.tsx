import { describe, expect, it } from "vite-plus/test";
import { renderToStaticMarkup } from "react-dom/server";
import { SceneView } from "./SceneView";
import type { ScenePayload } from "./types";

//: The options toggle is disabled only when the scene carries no option badges,
//: which is the served payload's way of saying no option names an entity on the
//: final solid.
function sceneWithChoices(choiceCount: number): ScenePayload {
  return {
    scene_version: 1,
    parts: [],
    legend: [],
    labels: [],
    choices: Array.from({ length: choiceCount }, (_, index) => ({
      label: String.fromCharCode(65 + index),
      detail: "a multiple-choice option",
      position: [0, 0, 0],
    })),
    bounds_min: [0, 0, 0],
    bounds_max: [1, 1, 1],
    triangle_count: 0,
    segment_count: 0,
  };
}

function optionsToggle(html: string): { label: string; input: string } {
  const match = /<label([^>]*)><input([^>]*)\/>options<\/label>/.exec(html);
  if (match === null) throw new Error("the options toggle is not in the markup");
  return { label: match[1], input: match[2] };
}

describe("SceneView", () => {
  it("disables the options toggle when no option names an entity", () => {
    const toggle = optionsToggle(renderToStaticMarkup(<SceneView scene={sceneWithChoices(0)} />));

    expect(toggle.label).toContain("disabled");
    expect(toggle.label).toContain(
      'title="This task has no multiple-choice option tied to the final solid"',
    );
    expect(toggle.input).toContain("disabled");
    expect(toggle.input).not.toContain("checked");
  });

  it("keeps the options toggle usable when an option names an entity", () => {
    const toggle = optionsToggle(renderToStaticMarkup(<SceneView scene={sceneWithChoices(2)} />));

    expect(toggle.label).not.toContain("disabled");
    expect(toggle.label).not.toContain("title=");
    expect(toggle.input).not.toContain("disabled");
    expect(toggle.input).toContain("checked");
  });
});
