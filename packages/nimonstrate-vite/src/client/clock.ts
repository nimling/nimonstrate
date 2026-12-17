import { call } from './rpc'

type Time = number | string | Date

function instant(value: Time): number {
  if (typeof value === 'number') return value
  const parsed = value instanceof Date ? value.getTime() : new Date(value).getTime()
  if (!Number.isFinite(parsed)) throw new Error(`Invalid date: ${value}`)
  return parsed
}

export class Clock {
  async install(options: { time?: Time } = {}): Promise<void> {
    await call('clock', { action: 'install', value: options.time === undefined ? undefined : instant(options.time) })
  }
  async fastForward(ticks: number | string): Promise<void> {
    await call('clock', { action: 'fastForward', value: ticks })
  }
  async runFor(ticks: number | string): Promise<void> {
    await call('clock', { action: 'runFor', value: ticks })
  }
  async pauseAt(time: Time): Promise<void> {
    await call('clock', { action: 'pauseAt', value: instant(time) })
  }
  async resume(): Promise<void> {
    await call('clock', { action: 'resume' })
  }
  async setFixedTime(time: Time): Promise<void> {
    await call('clock', { action: 'setFixedTime', value: instant(time) })
  }
  async setSystemTime(time: Time): Promise<void> {
    await call('clock', { action: 'setSystemTime', value: instant(time) })
  }
}
