import { type Pattern, type Timeout, allow } from './locator'
import { call, config, ms, unsupported } from './rpc'

export class DesktopLocator {
  constructor(readonly window: DesktopWindow, readonly target: string) {}

  private act(method: string, params: Record<string, unknown> = {}): Promise<any> {
    return call(`desktop.${method}`, { app: this.window.app, window: this.window.title, ...params })
  }
  async click(options: Timeout = {}): Promise<void> {
    allow('click', options, ['timeout'])
    await this.act('click', { target: this.target, timeout: ms(options.timeout) })
  }
  async type(value: string): Promise<void> {
    await this.click()
    await this.act('type', { text: value })
  }
  fill(value: string): Promise<void> {
    return this.type(value)
  }
  press(key: string): Promise<void> {
    return this.window.press(key)
  }
  check(not: boolean, timeout: number | undefined, params: Record<string, unknown>): Promise<unknown> {
    return this.act('expect', { target: this.target, not, timeout: ms(timeout ?? config.expect), ...params })
  }
}

export class DesktopWindow {
  constructor(readonly app: string, readonly title?: string) {}

  private locate(target: string): DesktopLocator {
    return new DesktopLocator(this, target)
  }
  getByRole(role: string, options: { name?: string } = {}): DesktopLocator {
    allow('getByRole', options, ['name'])
    return this.locate(options.name === undefined ? role : `${role}:${options.name}`)
  }
  getByText(value: Pattern): DesktopLocator {
    if (value instanceof RegExp) unsupported('desktop getByText as a RegExp')
    return this.locate(value)
  }
  getByLabel(value: Pattern): DesktopLocator {
    if (value instanceof RegExp) unsupported('desktop getByLabel as a RegExp')
    return this.locate(value)
  }
  async type(value: string): Promise<void> {
    await call('desktop.type', { app: this.app, window: this.title, text: value })
  }
  async press(keys: string): Promise<void> {
    await call('desktop.press', { app: this.app, window: this.title, keys })
  }
  async menu(menu: string, item: string): Promise<void> {
    await call('desktop.menu', { app: this.app, window: this.title, menu, item })
  }
  comment(target: string, text: string): Promise<Record<string, unknown>> {
    return call('comment', { app: this.app, window: this.title, target, text })
  }
}

export class Desktop {
  window(app: string, title?: string): DesktopWindow {
    return new DesktopWindow(app, title)
  }
}
