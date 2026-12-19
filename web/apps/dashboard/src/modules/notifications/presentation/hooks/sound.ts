// A short tone for a new notice (spec 0030 §9, P6), made with Web Audio: no sound file to load.

let ctx: AudioContext | undefined;

/** Plays the tone once. Browsers may refuse until the person has touched the page: then nothing. */
export function playTone(): void {
  try {
    const Ctx = window.AudioContext;
    if (!Ctx) return;
    ctx ??= new Ctx();
    const now = ctx.currentTime;
    const osc = ctx.createOscillator();
    const gain = ctx.createGain();
    osc.type = 'sine';
    osc.frequency.setValueAtTime(880, now);
    osc.frequency.setValueAtTime(1320, now + 0.09);
    gain.gain.setValueAtTime(0.0001, now);
    gain.gain.exponentialRampToValueAtTime(0.15, now + 0.02);
    gain.gain.exponentialRampToValueAtTime(0.0001, now + 0.3);
    osc.connect(gain).connect(ctx.destination);
    osc.start(now);
    osc.stop(now + 0.32);
  } catch {
    // No audio here: a notice without sound is still a notice.
  }
}
