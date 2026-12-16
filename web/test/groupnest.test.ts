import { describe, expect, test, vi } from "vitest";
import { endDrag, groupHeadTarget, startDrag, type Dragged } from "../src/reorder";

// A group dragged onto another's row (kumo #428, #477): its middle puts it in (a subgroup), its
// top or foot quarter before or after that group.
const at = (y: number) => {
  const ev = {
    defaultPrevented: false,
    preventDefault() {
      this.defaultPrevented = true;
    },
    dataTransfer: { dropEffect: "" },
    clientY: y,
    currentTarget: { getBoundingClientRect: () => ({ top: 0, height: 40 }) },
  };
  return ev as unknown as React.DragEvent<HTMLElement>;
};

describe("groupHeadTarget", () => {
  const drag: Dragged = { kind: "ws", id: "w2", lane: "" };
  test.each([
    [5, "place", "top"],
    [20, "into", undefined],
    [35, "place", "bottom"],
  ])("y %i: %s %s", (y, how, edge) => {
    const place = vi.fn();
    const into = vi.fn();
    const h = groupHeadTarget("w1", "ws::w1", "ws:in:w1", place, { can: () => true, drop: into });
    startDrag(drag);
    h.onDragOver(at(y));
    h.onDrop(at(y));
    endDrag();
    if (how === "into") {
      expect(into).toHaveBeenCalledWith(drag);
      expect(place).not.toHaveBeenCalled();
    } else {
      expect(place).toHaveBeenCalledWith(drag, edge);
      expect(into).not.toHaveBeenCalled();
    }
  });

  test("one that may not go in: before or after only", () => {
    const place = vi.fn();
    const into = vi.fn();
    const h = groupHeadTarget("w1", "ws::w1", "ws:in:w1", place, { can: () => false, drop: into });
    startDrag(drag);
    h.onDragOver(at(20));
    h.onDrop(at(20));
    endDrag();
    expect(into).not.toHaveBeenCalled();
    expect(place).toHaveBeenCalledWith(drag, "bottom");
  });
});
