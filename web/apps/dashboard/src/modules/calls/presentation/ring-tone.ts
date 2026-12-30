// A soft two-tone ring while a call rings for the person (spec 0069 §6), made with Web Audio so
// no sound file ships. Browsers that block audio before a click stay silent; the window still shows.

export function startRing(): () => void {
  const Ctx = typeof window === 'undefined' ? undefined : window.AudioContext;
  if (!Ctx) return () => {};
  let ctx: AudioContext;
  try {
    ctx = new Ctx();
  } catch {
    return () => {};
  }
  const beep = () => {
    for (const [freq, at] of [
      [440, 0],
      [480, 0.45],
    ] as const) {
      const osc = ctx.createOscillator();
      const gain = ctx.createGain();
      osc.frequency.value = freq;
      gain.gain.value = 0.05;
      osc.connect(gain).connect(ctx.destination);
      osc.start(ctx.currentTime + at);
      osc.stop(ctx.currentTime + at + 0.35);
    }
  };
  beep();
  const timer = setInterval(beep, 2500);
  return () => {
    clearInterval(timer);
    void ctx.close().catch(() => {});
  };
}
