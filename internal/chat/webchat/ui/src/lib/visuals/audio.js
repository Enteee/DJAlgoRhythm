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

// 2048 at 48 kHz is ~23 Hz per bin: enough to tell the bottom octaves of the
// spectrum apart, where a kick and a bass line live.
const FFT_SIZE = 2048;

/** Range the spectrum looks spans, log-spaced like hearing. */
const SPECTRUM_HZ = [40, 16000];
/** Per-band smoothing for the spectrum: quick up, slow down, like a meter. */
const SPECTRUM_ATTACK = 0.6;
const SPECTRUM_RELEASE = 0.12;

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
/** The quietest waveform peak the scope scales up to; below it is near silence. */
const WAVEFORM_FLOOR = 0.05;

/** A beat is bass this far above its recent average... */
const BEAT_RATIO = 1.4;
/** ...and no more often than this, which also caps pulses at 4 Hz. */
const BEAT_COOLDOWN_MS = 250;

const BREATH_PERIOD_MS = 8000;

/** Levels with nothing playing: still, rather than dead. */
const IDLE = Object.freeze({ bass: 0, mid: 0, high: 0, beat: false });

/**
 * Splits [low, high] Hz into `count` log-spaced bands and returns each band's
 * FFT bin range as [from, to] (inclusive). Every band gets at least one bin and
 * the ranges never go backwards, so the bottom bands -- narrower than a bin --
 * repeat a bin rather than reading nothing.
 *
 * @returns {Array<[number, number]>}
 */
export function bandEdges(count, sampleRate, fftSize, [low, high] = SPECTRUM_HZ) {
  const hzPerBin = sampleRate / fftSize;
  const lastBin = fftSize / 2 - 1;
  const ratio = high / low;
  const edges = [];

  for (let i = 0; i < count; i++) {
    const fromHz = low * ratio ** (i / count);
    const toHz = low * ratio ** ((i + 1) / count);
    const from = Math.min(lastBin, Math.max(1, Math.floor(fromHz / hzPerBin)));
    const to = Math.min(lastBin, Math.max(from, Math.ceil(toHz / hzPerBin) - 1));
    edges.push([from, to]);
  }

  return edges;
}

/** Where most sung energy lies, and the music range it is measured against. */
const VOICE_HZ = [300, 3000];
const MUSIC_HZ = [60, 12000];
/** The analyser's byte scale: 0 is minDecibels, 255 maxDecibels (defaults). */
const MIN_DB = -100;
const MAX_DB = -30;
/**
 * Below this average byte level over the music range the box hears nothing
 * worth judging: silence, or the music playing elsewhere (a Chromecast group).
 */
const AUDIBLE_LEVEL = 24;

/**
 * Whether a frame carries music at all, from its average byte level over the
 * music range.
 *
 * @param {Uint8Array} bins getByteFrequencyData output
 */
export function audible(bins, sampleRate, fftSize) {
  const hzPerBin = sampleRate / fftSize;
  const from = Math.ceil(MUSIC_HZ[0] / hzPerBin);
  const to = Math.min(bins.length - 1, Math.floor(MUSIC_HZ[1] / hzPerBin));
  let sum = 0;

  for (let bin = from; bin <= to; bin++) sum += bins[bin];

  return sum / (to - from + 1) >= AUDIBLE_LEVEL;
}

/**
 * The share of the music's power that lies where voices sing, 0-1. It rises
 * while someone sings and falls in instrumental passages, which is what the
 * big screen compares with the lyrics' timing. Not a voice detector: a lead
 * guitar raises it too, which is why only the correlation over half a minute
 * counts, never a single reading.
 *
 * @param {Uint8Array} bins getByteFrequencyData output
 * @returns {number}
 */
export function vocalRatio(bins, sampleRate, fftSize) {
  const hzPerBin = sampleRate / fftSize;
  const power = (byte) => 10 ** ((MIN_DB + (byte / 255) * (MAX_DB - MIN_DB)) / 10);

  let voice = 0;
  let total = 0;

  for (let bin = Math.ceil(MUSIC_HZ[0] / hzPerBin); bin <= MUSIC_HZ[1] / hzPerBin && bin < bins.length; bin++) {
    const p = power(bins[bin]);
    const hz = bin * hzPerBin;

    total += p;
    if (hz >= VOICE_HZ[0] && hz <= VOICE_HZ[1]) voice += p;
  }

  return total > 0 ? voice / total : 0;
}

export class AudioLevels {
  /** Whether real audio is driving the levels. */
  active = false;
  /**
   * Whether start() has finished trying, either way. Until then a missing
   * source means "not yet", not "none here".
   */
  settled = false;

  #starting = false;
  #context = null;
  #stream = null;
  #analyser = null;
  #bins = null;
  #smooth = { bass: 0, mid: 0, high: 0 };
  #peak = { bass: PEAK_FLOOR, mid: PEAK_FLOOR, high: PEAK_FLOOR };
  #bassAverage = 0;
  #lastBeat = 0;
  /** The last frame's reading, and the frame it was for. */
  #frameNow = -1;
  #frameLevels = IDLE;
  #edges = null;
  #spectrum = null;
  #spectrumPeak = PEAK_FLOOR;
  #samples = null;
  #waveform = null;
  #waveformPeak = WAVEFORM_FLOOR;

  /**
   * Tries to attach to the visuals source. Resolves either way; `active` says
   * whether it worked. Never falls back to a real microphone: a party mic
   * would make the wall react to the crowd, not the music.
   */
  async start() {
    if (this.#starting) return;
    this.#starting = true;

    try {
      await this.#attach();
    } finally {
      this.settled = true;
    }
  }

  async #attach() {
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
   * The current levels, each 0–1, plus whether this frame is a beat.
   *
   * Several readers may ask in one frame (the background and the
   * constellation): every requestAnimationFrame callback of a frame gets the
   * same timestamp, so a second call with the same `now` gets the same
   * reading. Reading twice would advance the beat detection's average twice
   * and hand the beat to whoever asked first.
   *
   * @param {number} now performance.now()
   * @param {boolean} playing whether a track is playing, for the fallback
   * @returns {{bass: number, mid: number, high: number, beat: boolean}}
   */
  levels(now, playing) {
    if (!this.active) return playing ? breathing(now) : IDLE;
    if (now === this.#frameNow) return this.#frameLevels;

    this.#analyser.getByteFrequencyData(this.#bins);

    const bass = this.#band('bass', BASS_HZ);
    const mid = this.#band('mid', MID_HZ);
    const high = this.#band('high', HIGH_HZ);

    this.#bassAverage += (bass - this.#bassAverage) * 0.05;
    const beat =
      bass > this.#bassAverage * BEAT_RATIO && bass > 0.3 && now - this.#lastBeat > BEAT_COOLDOWN_MS;
    if (beat) this.#lastBeat = now;

    this.#frameNow = now;
    this.#frameLevels = { bass, mid, high, beat };

    return this.#frameLevels;
  }

  /**
   * The current vocalRatio and whether anything is audible, or null without a
   * real source (nothing to check lyrics against). Reads a fresh frame of its
   * own, so it can be sampled on a timer independent of the animation.
   *
   * @returns {{ratio: number, audible: boolean} | null}
   */
  vocal() {
    if (!this.active) return null;

    this.#analyser.getByteFrequencyData(this.#bins);

    const rate = this.#context.sampleRate;

    return {
      ratio: vocalRatio(this.#bins, rate, FFT_SIZE),
      audible: audible(this.#bins, rate, FFT_SIZE),
    };
  }

  /**
   * The spectrum as `count` log-spaced bands, each 0-1, from the frame the last
   * levels() call read. One shared rolling peak normalises them, so the shape
   * between bands survives (bass louder than treble stays visible).
   *
   * @param {number} count
   * @param {number} now performance.now()
   * @param {boolean} playing
   * @returns {Float32Array}
   */
  spectrum(count, now, playing) {
    if (this.#spectrum?.length !== count) {
      this.#spectrum = new Float32Array(count);
      this.#edges = null;
    }

    if (!this.active) {
      fakeSpectrum(this.#spectrum, now, playing);
      return this.#spectrum;
    }

    this.#edges ??= bandEdges(count, this.#context.sampleRate, FFT_SIZE);

    let loudest = 0;
    const raw = this.#edges.map(([from, to]) => {
      let sum = 0;
      for (let i = from; i <= to; i++) sum += this.#bins[i];
      const level = sum / ((to - from + 1) * 255);
      loudest = Math.max(loudest, level);
      return level;
    });

    this.#spectrumPeak = Math.max(loudest, this.#spectrumPeak * PEAK_DECAY, PEAK_FLOOR);

    for (let i = 0; i < count; i++) {
      const level = Math.min(1, raw[i] / this.#spectrumPeak);
      const previous = this.#spectrum[i];
      const rate = level > previous ? SPECTRUM_ATTACK : SPECTRUM_RELEASE;
      this.#spectrum[i] = previous + (level - previous) * rate;
    }

    return this.#spectrum;
  }

  /**
   * The sound itself: the latest `count` samples of the waveform, -1..1,
   * scaled by a rolling peak so a quiet song still fills the scope. A gentle
   * stand-in without a real source.
   *
   * @param {number} count at most FFT_SIZE
   * @param {number} now performance.now()
   * @param {boolean} playing
   * @returns {Float32Array}
   */
  waveform(count, now, playing) {
    if (this.#waveform?.length !== count) this.#waveform = new Float32Array(count);

    if (!this.active) {
      fakeWaveform(this.#waveform, now, playing);
      return this.#waveform;
    }

    this.#samples ??= new Float32Array(FFT_SIZE);
    this.#analyser.getFloatTimeDomainData(this.#samples);

    let loudest = 0;
    for (let i = 0; i < count; i++) loudest = Math.max(loudest, Math.abs(this.#samples[i]));
    this.#waveformPeak = Math.max(loudest, this.#waveformPeak * PEAK_DECAY, WAVEFORM_FLOOR);

    for (let i = 0; i < count; i++) {
      this.#waveform[i] = Math.max(-1, Math.min(1, this.#samples[i] / this.#waveformPeak));
    }

    return this.#waveform;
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

/**
 * A spectrum-shaped stand-in without audio: a gentle downward slope (music
 * has more energy low than high) with slow waves running across it. Flat
 * zero when nothing plays.
 */
function fakeSpectrum(out, now, playing) {
  for (let i = 0; i < out.length; i++) {
    if (!playing) {
      out[i] = 0;
      continue;
    }

    const x = i / out.length;
    const wave = 0.5 + 0.5 * Math.sin(now / 1400 + x * 9) * Math.sin(now / 2300 - x * 4);
    out[i] = (0.55 - 0.35 * x) * (0.4 + 0.6 * wave);
  }
}

/** How loud the waveform stand-in is when nothing plays: a faint hum. */
const IDLE_WAVEFORM = 0.05;

/**
 * A waveform-shaped stand-in without audio: a few summed tones in simple
 * ratios, whose mix drifts and whose loudness breathes like the fake levels,
 * so a scope draws slowly turning figures. A faint hum when nothing plays.
 *
 * @param {Float32Array} out filled in place
 * @param {number} now performance.now()
 * @param {boolean} playing
 */
export function fakeWaveform(out, now, playing) {
  const phase = (now % BREATH_PERIOD_MS) / BREATH_PERIOD_MS;
  const loudness = playing ? 0.55 + 0.35 * (0.5 - 0.5 * Math.cos(phase * 2 * Math.PI)) : IDLE_WAVEFORM;
  const drift = now / 3000;

  for (let i = 0; i < out.length; i++) {
    const t = i / 48;
    const sum =
      Math.sin(t + drift) * 0.6 + Math.sin(t * 1.5 + drift * 0.7) * 0.3 + Math.sin(t * 2.01 - drift * 1.3) * 0.1;
    out[i] = Math.max(-1, Math.min(1, sum * loudness));
  }
}
