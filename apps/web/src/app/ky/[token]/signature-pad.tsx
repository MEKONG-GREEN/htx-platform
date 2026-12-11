'use client';

import { useEffect, useRef } from 'react';
import { vi } from '@htx/shared';

/** Giới hạn theo API (Signature trong openapi.yaml): tối đa 200 nét, mỗi nét tối đa 2000 điểm. */
const MAX_STROKES = 200;
const MAX_POINTS = 2000;

export type Strokes = number[][][];

/**
 * Khung ký bằng ngón tay (hoặc chuột). Nét vẽ lưu tọa độ chuẩn hóa 0..1 theo khung để server vẽ lại vào PDF.
 */
export function SignaturePad({
  strokes,
  onChange,
  invalid,
}: {
  strokes: Strokes;
  onChange: (next: Strokes) => void;
  invalid?: boolean;
}) {
  const canvas = useRef<HTMLCanvasElement>(null);
  const drawing = useRef<number[][] | null>(null);
  const live = useRef<Strokes>(strokes);

  useEffect(() => {
    live.current = strokes;
    redraw();
  }, [strokes]);

  function redraw() {
    const el = canvas.current;
    const ctx = el?.getContext('2d');
    if (!el || !ctx) return;
    const { width, height } = el.getBoundingClientRect();
    const ratio = window.devicePixelRatio || 1;
    el.width = Math.round(width * ratio);
    el.height = Math.round(height * ratio);
    ctx.scale(ratio, ratio);
    ctx.lineWidth = 2.2;
    ctx.lineCap = 'round';
    ctx.lineJoin = 'round';
    ctx.strokeStyle = getComputedStyle(el).color;
    const all = drawing.current ? [...live.current, drawing.current] : live.current;
    for (const stroke of all) {
      ctx.beginPath();
      stroke.forEach(([x = 0, y = 0], i) => {
        if (i === 0) ctx.moveTo(x * width, y * height);
        else ctx.lineTo(x * width, y * height);
      });
      if (stroke.length === 1) {
        const [x = 0, y = 0] = stroke[0] ?? [];
        ctx.lineTo(x * width + 0.1, y * height + 0.1);
      }
      ctx.stroke();
    }
  }

  function point(e: React.PointerEvent<HTMLCanvasElement>): number[] {
    const r = e.currentTarget.getBoundingClientRect();
    const clamp = (v: number) => Math.min(1, Math.max(0, v));
    return [clamp((e.clientX - r.left) / r.width), clamp((e.clientY - r.top) / r.height)];
  }

  return (
    <canvas
      ref={canvas}
      aria-label={vi.buyerSign.signBox}
      className={`h-40 w-full touch-none rounded-md border-2 border-dashed bg-surface-alt text-text ${
        invalid ? 'border-danger' : 'border-border'
      }`}
      onPointerDown={(e) => {
        if (live.current.length >= MAX_STROKES) return;
        e.currentTarget.setPointerCapture(e.pointerId);
        drawing.current = [point(e)];
        redraw();
      }}
      onPointerMove={(e) => {
        const d = drawing.current;
        if (!d || d.length >= MAX_POINTS) return;
        d.push(point(e));
        redraw();
      }}
      onPointerUp={() => {
        const d = drawing.current;
        drawing.current = null;
        if (d) onChange([...live.current, d]);
      }}
      onPointerCancel={() => {
        drawing.current = null;
        redraw();
      }}
    />
  );
}
