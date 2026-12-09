/*
 * The exam timer follows the server's clock, never the student's: a laptop that
 * is minutes off, or whose clock is changed during the exam, shows the same
 * countdown as everyone else.
 *
 * Each sample pairs a server time with the monotonic local time
 * (performance.now) at which it was valid, so later changes to the wall clock
 * do not move it. The estimate in use is the sample with the smallest
 * uncertainty, aged slightly so that fresh samples win ties.
 */

interface Sample {
  readonly serverMs: number
  readonly perfMs: number
  readonly uncertaintyMs: number
}

const MAX_SAMPLES = 10
// Quartz drifts well below 100 ppm; this only breaks ties in favour of fresh samples.
const AGE_PENALTY = 1e-4
// A one-way frame (timer.sync) carries an unknown network delay.
const ONE_WAY_UNCERTAINTY_MS = 250

export class ServerClock {
  private samples: Sample[] = []
  private best: Sample | null = null

  /** A round trip: the server answered at serverMs between sentPerf and receivedPerf. */
  addRoundTrip(serverMs: number, sentPerf: number, receivedPerf: number): void {
    const rtt = Math.max(0, receivedPerf - sentPerf)
    this.add({ serverMs, perfMs: sentPerf + rtt / 2, uncertaintyMs: rtt / 2 })
  }

  /** A message the server sent at serverMs and that arrived at receivedPerf. */
  addOneWay(serverMs: number, receivedPerf: number): void {
    this.add({ serverMs, perfMs: receivedPerf, uncertaintyMs: ONE_WAY_UNCERTAINTY_MS })
  }

  /** A remembered offset from the wall clock, for a start without the network. */
  seedFromOffset(offsetMs: number, uncertaintyMs: number): void {
    this.add({ serverMs: Date.now() + offsetMs, perfMs: performance.now(), uncertaintyMs })
  }

  get hasSample(): boolean {
    return this.best !== null
  }

  /** The server's current time, in epoch milliseconds. */
  now(): number {
    const best = this.best
    return best === null ? Date.now() : best.serverMs + (performance.now() - best.perfMs)
  }

  /** How far the server's clock is from this device's wall clock. */
  offsetMs(): number {
    return this.now() - Date.now()
  }

  private add(sample: Sample): void {
    if (!Number.isFinite(sample.serverMs)) {
      return
    }
    this.samples = [...this.samples.slice(-(MAX_SAMPLES - 1)), sample]
    const nowPerf = performance.now()
    const score = (candidate: Sample): number =>
      candidate.uncertaintyMs + (nowPerf - candidate.perfMs) * AGE_PENALTY
    this.best = this.samples.reduce((best, candidate) =>
      score(candidate) < score(best) ? candidate : best,
    )
  }
}
