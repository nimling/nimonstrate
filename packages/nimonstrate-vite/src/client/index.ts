export { boot, close, defineConfig, devices, test, list, run, fixtureNames } from './test'
export { expect } from './expect'
export { Locator } from './locator'
export { APIRequestContext, APIResponse, BrowserContext, Page, Request, Response } from './page'
export { Desktop, DesktopLocator, DesktopWindow } from './desktop'
export {
  appendFileSync,
  basename,
  delimiter,
  dirname,
  existsSync,
  extname,
  fileURLToPath,
  isAbsolute,
  join,
  mkdirSync,
  normalize,
  pathToFileURL,
  readdirSync,
  readFileSync,
  relative,
  resolve,
  rmSync,
  sep,
  unlinkSync,
  writeFileSync,
} from './node'
export { test as default } from './test'
