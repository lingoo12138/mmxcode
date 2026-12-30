// 用 CDP 点一下页面：看看新的 React 后台里筛账号、抽屉、勾选、命令面板、
// 侧栏收放、明暗切换、弹窗和右下角那句话是不是真的能用。
//
// 用法：node scripts/uicheck.mjs [http://127.0.0.1:8793]
//
// 按按钮一律走真实的鼠标按下/抬起（Input.dispatchMouseEvent），不用
// el.click()：浮层里按钮被 inert 罩住时 el.click() 照样「点得到」。
import { spawn } from 'node:child_process'
import { setTimeout as sleep } from 'node:timers/promises'

const chrome = 'C:/Program Files/Google/Chrome/Application/chrome.exe'
const base = process.argv[2] || 'http://127.0.0.1:8793'
const port = 9333

const proc = spawn(chrome, [
  '--headless=new', '--disable-gpu', `--remote-debugging-port=${port}`,
  '--user-data-dir=' + process.env.TEMP + '/mmx-cdp-profile', 'about:blank',
], { stdio: 'ignore' })

process.on('exit', () => proc.kill())

let target = null
for (let i = 0; i < 40; i++) {
  await sleep(300)
  try {
    const list = await (await fetch(`http://127.0.0.1:${port}/json/list`)).json()
    target = list.find((t) => t.type === 'page')
    if (target) break
  } catch (e) { /* 还没起来 */ }
}
if (!target) throw new Error('chrome 没有起来')

const ws = new WebSocket(target.webSocketDebuggerUrl)
await new Promise((res, rej) => { ws.onopen = res; ws.onerror = rej })

let id = 0
const pending = new Map()
ws.onmessage = (ev) => {
  const msg = JSON.parse(ev.data)
  if (msg.id && pending.has(msg.id)) {
    pending.get(msg.id)(msg)
    pending.delete(msg.id)
  }
}
function send(method, params = {}) {
  const mid = ++id
  return new Promise((res) => {
    pending.set(mid, res)
    ws.send(JSON.stringify({ id: mid, method, params }))
  })
}

async function evaluate(expression) {
  const r = await send('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true })
  if (r.result?.exceptionDetails) throw new Error(JSON.stringify(r.result.exceptionDetails))
  return r.result?.result?.value
}

async function waitFor(expression, ms = 6000) {
  for (let t = 0; t < ms; t += 150) {
    if (await evaluate(expression)) return true
    await sleep(150)
  }
  return false
}

// 按下/抬起一次真实鼠标：坐标由调用方给。
async function mouse(x, y) {
  await send('Input.dispatchMouseEvent', { type: 'mouseMoved', x, y, buttons: 0 })
  await send('Input.dispatchMouseEvent', { type: 'mousePressed', x, y, button: 'left', clickCount: 1 })
  await send('Input.dispatchMouseEvent', { type: 'mouseReleased', x, y, button: 'left', clickCount: 1 })
  await sleep(250)
}

// clickEl 找一个元素，真的鼠标点它中心。find 是一句返回 Element 的 JS 表达式。
async function clickEl(find) {
  const box = await evaluate(`(() => {
    const el = (() => { return ${find} })()
    if (!el) return ''
    el.scrollIntoView({ block: 'center' })
    const r = el.getBoundingClientRect()
    if (!r.width || !r.height) return ''
    return JSON.stringify({ x: r.x + r.width / 2, y: r.y + r.height / 2 })
  })()`)
  if (!box) return false
  const { x, y } = JSON.parse(box)
  await mouse(x, y)
  return true
}

async function goto(url) {
  await send('Page.navigate', { url })
  await sleep(400)
}

async function key(k, code, vk, mods = 0) {
  await send('Input.dispatchKeyEvent', { type: 'keyDown', key: k, code, windowsVirtualKeyCode: vk, modifiers: mods })
  await send('Input.dispatchKeyEvent', { type: 'keyUp', key: k, code, windowsVirtualKeyCode: vk, modifiers: mods })
  await sleep(250)
}

// typeIn 往一个输入框里打字：先真的点一下把它聚焦，再用 insertText。
async function typeIn(find, text) {
  const ok = await clickEl(find)
  if (!ok) return false
  await send('Input.insertText', { text })
  await sleep(250)
  return true
}

await send('Page.enable')
await send('Runtime.enable')
await send('Emulation.setDeviceMetricsOverride', {
  width: 1440, height: 900, deviceScaleFactor: 1, mobile: false,
})

const out = {}
const byText = (sel, text) =>
  `Array.prototype.slice.call(document.querySelectorAll(${JSON.stringify(sel)})).find(x => x.textContent.trim() === ${JSON.stringify(text)})`

// ------------------------------------------------------------ 概览
await goto(base + '/')
out.overviewLoaded = await waitFor('document.querySelectorAll(".surface").length > 3')
out.overviewTitle = await evaluate('document.querySelector("h1") ? document.querySelector("h1").textContent : ""')
out.overviewStats = await evaluate('document.querySelectorAll("main a.surface, div.surface").length')

// ------------------------------------------------------------ 账号
await goto(base + '/accounts')
out.rows = await waitFor('document.querySelectorAll("tbody tr").length > 0')
out.rowCount = await evaluate('document.querySelectorAll("tbody tr").length')

// 筛账号：写两个字进去，看还剩几行。
await typeIn('document.querySelector(\'input[type="search"]\')', '备用')
await sleep(300)
out.shownAfterSearch = await evaluate('document.querySelectorAll("tbody tr").length')
out.statusAfterSearch = await evaluate(
  '[].map.call(document.querySelectorAll(\'[role="status"]\'), e => e.textContent).join(" | ")')

// 清掉搜索，点状态药丸「已登出」。
await clickEl('document.querySelector(\'input[type="search"]\')')
await send('Input.dispatchKeyEvent', { type: 'keyDown', key: 'a', code: 'KeyA', windowsVirtualKeyCode: 65, modifiers: 2 })
await send('Input.dispatchKeyEvent', { type: 'keyUp', key: 'a', code: 'KeyA', windowsVirtualKeyCode: 65, modifiers: 2 })
await key('Backspace', 'Backspace', 8)
await sleep(300)
out.shownAfterClear = await evaluate('document.querySelectorAll("tbody tr").length')

await clickEl(`(() => {
  const b = Array.prototype.slice.call(document.querySelectorAll('button[aria-pressed]')).find(x => x.textContent.indexOf('已登出') >= 0)
  return b
})()`)
await sleep(300)
out.shownAfterChip = await evaluate('document.querySelectorAll("tbody tr").length')
out.chipPressed = await evaluate('document.querySelectorAll(\'button[aria-pressed="true"]\').length')
await clickEl(`(() => {
  const b = Array.prototype.slice.call(document.querySelectorAll('button[aria-pressed]')).find(x => x.textContent.trim().indexOf('全部') === 0)
  return b
})()`)
await sleep(300)
out.shownAfterAll = await evaluate('document.querySelectorAll("tbody tr").length')

// 勾一个号：底下那条批量栏浮出来。
await clickEl('document.querySelector(\'[role="checkbox"][aria-label="选 主号"]\')')
await sleep(300)
out.bulkBar = await evaluate('document.querySelector(\'[role="region"][aria-label="批量操作"]\') ? document.querySelector(\'[role="region"][aria-label="批量操作"]\').textContent : ""')
// 取消：批量栏收回去。
await clickEl(`(() => {
  const region = document.querySelector('[role="region"][aria-label="批量操作"]')
  if (!region) return null
  return Array.prototype.slice.call(region.querySelectorAll('button')).find(x => x.textContent.trim() === '取消')
})()`)
await sleep(300)
out.bulkBarGone = await evaluate('!document.querySelector(\'[role="region"][aria-label="批量操作"]\')')

// 点一行：抽屉打开，看得见详情。
await clickEl(byText('tbody tr td:nth-child(2) button', '主号'))
await sleep(400)
out.drawerOpen = await evaluate('!!Array.prototype.slice.call(document.querySelectorAll(\'[role="dialog"]\')).find(d => d.textContent.indexOf("读一次额度") >= 0)')
out.drawerName = await evaluate('(() => { const i = document.getElementById("drawer-name"); return i ? i.value : "" })()')
await key('Escape', 'Escape', 27)
await sleep(300)
out.drawerClosed = await evaluate('!Array.prototype.slice.call(document.querySelectorAll(\'[role="dialog"]\')).find(d => d.textContent.indexOf("读一次额度") >= 0)')

// 命令面板：Ctrl+K 弹出来，里面有几条能跳的。
await send('Input.dispatchKeyEvent', { type: 'keyDown', key: 'k', code: 'KeyK', windowsVirtualKeyCode: 75, modifiers: 2 })
await send('Input.dispatchKeyEvent', { type: 'keyUp', key: 'k', code: 'KeyK', windowsVirtualKeyCode: 75, modifiers: 2 })
await sleep(350)
out.paletteOpen = await evaluate('!!document.querySelector(\'[role="dialog"] [cmdk-list]\') || !!document.querySelector(\'[cmdk-input]\')')
out.paletteItems = await evaluate('document.querySelectorAll(\'[cmdk-item]\').length')
await key('Escape', 'Escape', 27)
await sleep(250)
out.paletteClosed = await evaluate('!document.querySelector(\'[cmdk-input]\')')

// 侧栏能收成一条图标道，记在 localStorage 里。
const beforeSide = await evaluate('document.querySelector("aside") ? document.querySelector("aside").getBoundingClientRect().width : 0')
await clickEl('document.querySelector(\'button[aria-label="收起侧栏"]\')')
await sleep(350)
out.sideMinWidth = await evaluate('document.querySelector("aside") ? document.querySelector("aside").getBoundingClientRect().width : 0')
out.sideStored = await evaluate('localStorage.getItem("mmxcode-side")')
await clickEl('document.querySelector(\'button[aria-label="摊开侧栏"]\')')
await sleep(350)
out.sideBackWidth = await evaluate('document.querySelector("aside") ? document.querySelector("aside").getBoundingClientRect().width : 0')
out.sideBefore = beforeSide

// 明暗切换：按一下太阳/月亮，<html> 上的 data-theme 换过去。
const themeBefore = await evaluate('document.documentElement.getAttribute("data-theme")')
await clickEl('document.querySelector(\'button[aria-label="换个深浅"]\')')
await sleep(250)
const themeAfter = await evaluate('document.documentElement.getAttribute("data-theme")')
out.theme = themeBefore + ' -> ' + themeAfter
out.themeStored = await evaluate('localStorage.getItem("mmxcode-theme")')
await clickEl('document.querySelector(\'button[aria-label="换个深浅"]\')')
await sleep(200)

// ------------------------------------------------------------ 用量
await goto(base + '/usage')
out.usageLoaded = await waitFor('document.querySelectorAll("svg.recharts-surface").length > 0')
out.usageChart = await evaluate('document.querySelectorAll("svg.recharts-surface").length')
// 点「表格」展开：里面有按天的明细。
await clickEl(byText('button', '表格'))
await sleep(400)
out.usageTable = await evaluate('!!document.querySelector("[data-radix-collection-item]") || document.querySelectorAll("div[role=region]").length')

// ------------------------------------------------------------ 出口
await goto(base + '/egress')
out.egressLoaded = await waitFor('(' + byText('button', '测试') + ') != null')
out.egressTest = await clickEl(byText('button', '测试'))
out.egressToastAppeared = await waitFor('!!document.querySelector("[data-sonner-toast]")', 8000)
out.egressToast = await evaluate('[].map.call(document.querySelectorAll("[data-sonner-toast]"), e => e.textContent).join(" | ")')

// ------------------------------------------------------------ 密钥
await goto(base + '/keys')
out.keysLoaded = await waitFor('document.getElementById("key-name") != null')
out.keyInput = await typeIn('document.getElementById("key-name")', '脚本申请的')
await clickEl(byText('button', '申请一把'))
out.freshKeyAppeared = await waitFor('!!document.querySelector("[data-sonner-toast]")', 5000)
out.freshKey = await evaluate('[].map.call(document.querySelectorAll("[data-sonner-toast]"), e => e.textContent).join(" | ")')
out.freshShown = await evaluate('!!document.querySelector("code")')

// ------------------------------------------------------------ 登录
await goto(base + '/login')
out.loginLoaded = await waitFor('(' + byText('button', '开始登录') + ') != null')
await clickEl(byText('button', '开始登录'))
out.loginCodeShown = await waitFor('document.body.innerText.indexOf("验证码") >= 0', 5000)
out.loginCode = await evaluate('document.body.innerText.indexOf("验证码") >= 0 ? "有验证码" : document.body.innerText.slice(0, 200)')

console.log(JSON.stringify(out, null, 2))
ws.close()
proc.kill()
process.exit(0)
