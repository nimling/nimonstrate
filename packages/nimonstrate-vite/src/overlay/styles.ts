export const styles = `
:host { all: initial; }
.root { position: fixed; inset: 0; pointer-events: none; font: 500 14px/1.3 -apple-system, "Segoe UI", Helvetica, Arial, sans-serif; color: #fff; }
.root.off { display: none; }
.root.hidden { visibility: hidden; }
.spot { position: absolute; inset: 0; width: 100%; height: 100%; }
.spot .dim { fill: #000; fill-opacity: 0; transition: fill-opacity 300ms ease; }
.spot.on .dim { fill-opacity: var(--dim, 0.6); }
.spot .hole { transition: x 300ms ease, y 300ms ease, width 300ms ease, height 300ms ease, rx 300ms ease, ry 300ms ease; }
.cursor { position: absolute; left: 0; top: 0; will-change: transform; }
.cursor .shape { display: block; transform-origin: 15% 10%; transition: transform 90ms ease; filter: drop-shadow(0 1px 2px rgba(0,0,0,.35)); }
.cursor.dot .shape, .cursor.ring .shape { transform-origin: 50% 50%; }
.cursor.pressed .shape { transform: scale(.82); }
.ripple { position: absolute; left: 0; top: 0; border-radius: 50%; transform: translate(-50%, -50%) scale(0); animation: ripple 480ms ease-out forwards; }
.ripple.pulse { animation: pulse 480ms ease-out forwards; }
@keyframes ripple { 0% { transform: translate(-50%, -50%) scale(.2); opacity: .7; } 100% { transform: translate(-50%, -50%) scale(1.6); opacity: 0; } }
@keyframes pulse { 0% { transform: translate(-50%, -50%) scale(.6); opacity: .9; } 60% { transform: translate(-50%, -50%) scale(1.1); opacity: .5; } 100% { transform: translate(-50%, -50%) scale(1.25); opacity: 0; } }
.keys { position: absolute; left: 50%; transform: translateX(-50%); display: flex; gap: 6px; align-items: center; }
.keys.bottom { bottom: 72px; }
.keys.top { top: 24px; }
.keys.off { display: none; }
.cap { display: inline-flex; align-items: center; justify-content: center; min-width: 34px; height: 34px; padding: 0 10px; border-radius: 8px; background: rgba(28,28,30,.92); color: #fff; font-size: 15px; font-weight: 600; box-shadow: 0 2px 0 rgba(0,0,0,.6), 0 4px 12px rgba(0,0,0,.35); border: 1px solid rgba(255,255,255,.18); opacity: 0; transform: translateY(6px); transition: opacity 160ms ease, transform 160ms ease; }
.cap.on { opacity: 1; transform: translateY(0); }
.cap.fade { opacity: 0; transform: translateY(-4px); transition: opacity 280ms ease, transform 280ms ease; }
.caption { position: absolute; left: 50%; transform: translateX(-50%); max-width: 70%; padding: 10px 18px; border-radius: 999px; background: rgba(20,20,22,.9); color: #fff; font-size: 16px; text-align: center; opacity: 0; transition: opacity 240ms ease; box-shadow: 0 6px 24px rgba(0,0,0,.35); white-space: pre-wrap; }
.caption.bottom { bottom: 24px; }
.caption.top { top: 24px; }
.caption.on { opacity: 1; }
.marks { position: absolute; inset: 0; }
.masks { position: fixed; inset: 0; pointer-events: none; }
.mask { position: absolute; }
.burst { position: absolute; width: 0; height: 0; }
.bit { position: absolute; left: 0; top: 0; transform: translate(-50%, -50%); will-change: transform, opacity; }
.bit.confetti { border-radius: 2px; }
.bit.emoji { line-height: 1; }
.mark { position: absolute; left: 0; top: 0; min-width: 18px; height: 18px; padding: 0 4px; border-radius: 4px; background: #e11d48; color: #fff; font-size: 12px; font-weight: 700; line-height: 18px; text-align: center; box-shadow: 0 1px 3px rgba(0,0,0,.5); transform: translate(-2px, -2px); }
.mark-box { position: absolute; left: 0; top: 0; border: 1.5px solid #e11d48; border-radius: 3px; box-sizing: border-box; }
`
