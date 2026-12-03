import { describe, expect, it } from "vite-plus/test";
import { renderToStaticMarkup } from "react-dom/server";
import { ChoicesContent } from "./TaskDetail";

const CHOICES = [
  { label: "A", candidate: "the vertex whose position is (44, 100, 0)" },
  { label: "B", candidate: "the vertex whose position is (30, 100, 0)" },
];

describe("ChoicesContent", () => {
  it("labels every option and marks the gold answer", () => {
    const html = renderToStaticMarkup(<ChoicesContent choices={CHOICES} answer="A" />);

    expect(html).toContain(">A<");
    expect(html).toContain(">B<");
    expect(html).toContain("the vertex whose position is (44, 100, 0)");
    expect(html).toContain('class="choice correct"');
    expect(html).toContain(">correct<");
  });

  it("does not mark an option when the answer is not a label", () => {
    const html = renderToStaticMarkup(<ChoicesContent choices={CHOICES} answer="12.57" />);

    expect(html).not.toContain('class="choice correct"');
    expect(html).not.toContain(">correct<");
  });
});
