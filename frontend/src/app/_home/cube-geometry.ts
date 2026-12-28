// heights are the five slabs' heights in px, top to bottom (cube-hero.tsx, cube-3d.ts, cube.css).
export const heights = [46, 54, 66, 48, 54] as const;

// offsets returns each slab's vertical centre relative to the cube's centre, top to bottom, for the
// given gap between slabs: 3 px when closed, 54 px when the cube opens on scroll.
export function offsets(gap: number): number[] {
  const total = heights.reduce<number>((a, h) => a + h, 0) + gap * (heights.length - 1);
  let y = -total / 2;
  return heights.map((h) => {
    const centre = y + h / 2;
    y += h + gap;
    return centre;
  });
}
