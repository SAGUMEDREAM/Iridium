// A computer's wheel and touchpad, read as a finger's swipe (kumo #277): which way the fingers
// went, and when the gesture an event is part of began.

const px = (e: WheelEvent, d: number) => d * (e.deltaMode === 1 ? 16 : e.deltaMode === 2 ? innerHeight : 1);

/** How far up, px, as the content under them would go (down is negative): with natural scrolling
 *  (a Mac's own) the way the fingers went; without it, as the page scrolls everywhere else. */
export const fingersUp = (e: WheelEvent) => px(e, e.deltaY);

/** How far left, px, the same way (right is negative). */
export const fingersLeft = (e: WheelEvent) => px(e, e.deltaX);

/** A pause this long between two wheel events ends a gesture; a touchpad's momentum comes in
 *  steps far shorter, so it stays the gesture of the fingers that flung it. */
export const WHEEL_PAUSE = 250;

let last = -Infinity;
let began = -Infinity;
if (typeof window !== "undefined")
  window.addEventListener(
    "wheel",
    (e) => {
      if (e.timeStamp - last > WHEEL_PAUSE) began = e.timeStamp;
      last = e.timeStamp;
    },
    { capture: true, passive: true },
  );

/** When the gesture the wheel event being handled now is part of began (its timeStamp's clock).
 *  A sheet brought out by one gesture is not put away by that gesture's momentum. */
export const wheelBegan = () => began;
