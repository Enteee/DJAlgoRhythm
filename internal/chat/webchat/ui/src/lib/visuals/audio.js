// How loud the music is right now, in three bands, for the big screen.
//
// On the appliance PipeWire offers a virtual microphone carrying whatever the
// speakers play ("DJAlgoRhythm visuals", appliance/desktop.nix), and a Chromium
// policy grants it to the room's own loopback origin without a prompt. Nowhere
// else is there a source, and outside a secure context (a guest on
// http://10.42.0.1) there is not even navigator.mediaDevices, so everyone else
// gets a slow synthetic breathing curve and the same visuals at a calmer pace.

/** The PipeWire node's description, which is what Chromium shows as its label. */
const SOURCE_LABEL = 'DJAlgoRhythm visuals';

const FFT_SIZE = 1024;

/** Band edges in Hz. */
const BASS_HZ = [20, 150];
const MID_HZ = [150, 2000];
const HIGH_HZ = [2000, 12000];

/**
 * Smoothing per frame: rises fast so a kick lands on time, falls slowly so
 * the picture does not flicker. Also what keeps brightness changes gentle.
 */
const ATTACK = 0.5;
const RELEASE = 0.08;

/** How fast the rolling peak forgets a loud passage, per frame. */
const PEAK_DECAY = 0.997;
/** Below this the peak is not trusted, so silence does not get amplified. */
const PEAK_FLOOR = 0.02;

/** A beat is bass this far above its recent average... */
const BEAT_RATIO = 1.4;
/** ...and no more often than this, which also caps pulses at 4 Hz. */
const BEAT_COOLDOWN_MS = 250;

const BREATH_PERIOD_MS = 8000;

/** Levels with nothing playing: still, rather than dead. */
const IDLE = Object.freeze({ bass: 0, mid: 0, high: 0, beat: false });

export class AudioLevels {
  /** Whether real audio is driving the levels. */
  active = false;

  #starting = false;
  #context = null;
  #stream = null;
  #analyser = null;
  #bins = null;
  #smooth = { bass: 0, mid: 0, high: 0 };
  #peak = { bass: PEAK_FLOOR, mid: PEAK_FLOOR, high: PEAK_FLOOR };
  #bassAverage = 0;
  #lastBeat = 0;

  /**
   * Tries to attach to the visuals source. Resolves either way; `active` says
   * whether it worked. Never falls back to a real microphone: a party mic
   * would make the wall react to the crowd, not the music.
   */
  async start() {
    if (this.#starting) return;
    this.#starting = true;

    if (typeof window === 'undefined' || !window.isSecureContext || !navigator.mediaDevices) {
      return;
    }

    try {
      // Device labels are only visible once some capture was granted, so ask
      // for the default first and switch to ours by label.
      const probe = await navigator.mediaDevices.getUserMedia({ audio: true });
      const devices = await navigator.mediaDevices.enumerateDevices();
      probe.getTracks().forEach((track) => track.stop());

      const source = devices.find((d) => d.kind === 'audioinput' && d.label.includes(SOURCE_LABEL));
      if (!source) return;

      this.#stream = await navigator.mediaDevices.getUserMedia({
        audio: {
          deviceId: { exact: source.deviceId },
          // All three exist to make speech intelligible, and each one ruins
          // music: the gain control alone flattens every drop.
          echoCancellation: false,
          noiseSuppression: false,
          autoGainControl: false,
        },
      });

      // Listening only: an ordinary AudioContext also opens an output to the
      // speakers, and on the appliance that output carried the captured music
      // back out, a few hundred milliseconds late -- the room sounded like a
      // hall. sinkId 'none' (Chrome 110+) gives a context with no output at
      // all. Where it is not supported, no visuals beat an echo.
      try {
        this.#context = new AudioContext({ sinkId: { type: 'none' } });
      } catch {
        this.stop();
        return;
      }
      if (!this.#context.sinkId || this.#context.sinkId.type !== 'none') {
        this.stop();
        return;
      }
      this.#analyser = this.#context.createAnalyser();
      this.#analyser.fftSize = FFT_SIZE;
      this.#analyser.smoothingTimeConstant = 0;
      this.#context.createMediaStreamSource(this.#stream).connect(this.#analyser);
      this.#bins = new Uint8Array(this.#analyser.frequencyBinCount);
      this.active = true;
    } catch {
      this.stop();
    }
  }

  stop() {
    this.#starting = false;
    this.#stream?.getTracks().forEach((track) => track.stop());
    this.#context?.close().catch(() => {});
    this.#stream = null;
    this.#context = null;
    this.#analyser = null;
    this.active = false;
  }

  /**
   * The current levels, each 0–1, plus whether this frame is a beat. Call once
   * per animation frame.
   *
   * @param {number} now performance.now()
   * @param {boolean} playing whether a track is playing, for the fallback
   * @returns {{bass: number, mid: number, high: number, beat: boolean}}
   */
  levels(now, playing) {
    if (!this.active) return playing ? breathing(now) : IDLE;

    this.#analyser.getByteFrequencyData(this.#bins);

    const bass = this.#band('bass', BASS_HZ);
    const mid = this.#band('mid', MID_HZ);
    const high = this.#band('high', HIGH_HZ);

    this.#bassAverage += (bass - this.#bassAverage) * 0.05;
    const beat =
      bass > this.#bassAverage * BEAT_RATIO && bass > 0.3 && now - this.#lastBeat > BEAT_COOLDOWN_MS;
    if (beat) this.#lastBeat = now;

    return { bass, mid, high, beat };
  }

  /** One band's level: mean magnitude, normalised by its peak, smoothed. */
  #band(name, [low, high]) {
    const hzPerBin = this.#context.sampleRate / FFT_SIZE;
    const from = Math.max(1, Math.floor(low / hzPerBin));
    const to = Math.min(this.#bins.length - 1, Math.ceil(high / hzPerBin));

    let sum = 0;
    for (let i = from; i <= to; i++) sum += this.#bins[i];
    const raw = sum / ((to - from + 1) * 255);

    // A rolling peak instead of a fixed scale, so a quiet acoustic song and a
    // mastered-loud club track both use the whole range.
    this.#peak[name] = Math.max(raw, this.#peak[name] * PEAK_DECAY, PEAK_FLOOR);
    const level = Math.min(1, raw / this.#peak[name]);

    const previous = this.#smooth[name];
    const rate = level > previous ? ATTACK : RELEASE;
    this.#smooth[name] = previous + (level - previous) * rate;

    return this.#smooth[name];
  }
}

/** A slow, music-shaped stand-in: a breath every eight seconds, no beats. */
function breathing(now) {
  const phase = (now % BREATH_PERIOD_MS) / BREATH_PERIOD_MS;
  const swell = 0.5 - 0.5 * Math.cos(phase * 2 * Math.PI);

  return { bass: 0.25 + 0.25 * swell, mid: 0.3, high: 0.15 + 0.1 * swell, beat: false };
}
