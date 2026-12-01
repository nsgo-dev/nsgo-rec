export type Lang = 'en' | 'zh'

export const SITE_URL = 'https://reel.nsgo.dev'
export const REPO_URL = 'https://github.com/nsgo-dev/nsgo-reel'
export const RELEASES_URL = `${REPO_URL}/releases`
export const NSGO_URL = 'https://github.com/nsgo-dev/nsgo'
export const ZOOM_ISSUE_URL = `${REPO_URL}/issues/3`

export const LANG_PATH: Record<Lang, string> = { en: '/', zh: '/zh/' }
export const HTML_LANG: Record<Lang, string> = { en: 'en', zh: 'zh-CN' }
export const OG_LOCALE: Record<Lang, string> = { en: 'en_US', zh: 'zh_CN' }

export interface Card {
  title: string
  body: string
}

export interface Dict {
  meta: { title: string; description: string; ogImageAlt: string }
  nav: { aria: string; features: string; how: string; download: string; faq: string; cta: string; langLabel: string; langName: string; home: string }
  hero: {
    badgeTag: string
    badge: string
    titleLead: string
    titleHi: string
    sub: string
    primary: string
    secondary: string
    platforms: { mac: string; windows: string; linux: string; soon: string }
    hudAlt: string
    mock: {
      url: string
      app: string
      menu: readonly [string, string, string, string, string]
      period: string
      kpis: readonly { label: string; value: string; delta: string; up: boolean }[]
      chart: string
      thisYear: string
      lastYear: string
      months: readonly string[]
      peak: string
      orders: string
      people: readonly { initial: string; name: string; time: string; amount: string }[]
    }
  }
  chips: { aria: string; tags: readonly string[] }
  features: {
    eyebrow: string
    title: string
    shortcut: Card & { start: string }
    clean: Card & { yours: string; theirs: string }
    trim: Card & { alt: string }
    panel: Card & { alt: string }
    soon: { label: string; zoom: string; issue: string; windows: string; linux: string }
  }
  how: {
    eyebrow: string
    title: string
    select: Card & { free: string; record: string }
    countdown: Card & { startNow: string; space: string; cancel: string }
    save: Card & { name: string; save: string; toast: string }
  }
  scenes: {
    eyebrow: string
    title: string
    demo: Card
    bug: Card & { tag: string; status: string; issue: string; file: string; assignee: string; initial: string }
    docs: Card & { file: string; heading: string; para: string }
    async: Card & { channel: string; initial: string; author: string; time: string; clip: string }
  }
  download: {
    eyebrow: string
    title: string
    tabsAria: string
    mac: { tab: string; title: string; cta: string; ctaVersion: string; releases: string; noRelease: string; meta: string; source: string }
    soon: { windows: string; linux: string; title: string; badge: string; meta: string; cta: string }
  }
  faq: { eyebrow: string; title: string; items: readonly (readonly [string, string])[] }
  cta: { title: string; sub: string; button: string; saved: string; gif: string }
  footer: {
    tagline: string
    product: string
    resources: string
    openSource: string
    changelog: string
    reportIssue: string
    source: string
    license: string
    nsgo: string
    copyright: string
    builtWith: string
  }
  notFound: { title: string; body: string; back: string }
}

const en: Dict = {
  meta: {
    title: 'Reel — a lightweight screen recorder for macOS',
    description: 'Record a region, a window or the whole screen to MP4 or GIF, trim it and save it. Free and open source, built with NSGo.',
    ogImageAlt: 'Reel: screen recording, made light',
  },
  nav: { aria: 'Main', features: 'Features', how: 'How it works', download: 'Download', faq: 'FAQ', cta: 'Download free', langLabel: '简体中文', langName: 'Switch to Simplified Chinese', home: 'Reel home' },
  hero: {
    badgeTag: 'Open source',
    badge: 'Free under Apache-2.0, on GitHub',
    titleLead: 'Screen recording, ',
    titleHi: 'made light',
    sub: 'Press ⌥⇧R, drag a region and record. Trim the ends and save an MP4 or a GIF. No account, no upload.',
    primary: 'Download for Mac',
    secondary: 'View on GitHub',
    platforms: { mac: 'macOS 15+ · Apple silicon', windows: 'Windows', linux: 'Linux', soon: 'coming soon' },
    hudAlt: "Reel's floating recording bar with the elapsed time, Stop, Restart and Discard",
    mock: {
      url: 'app.orbit.example/analytics',
      app: 'Orbit',
      menu: ['Overview', 'Orders', 'Customers', 'Reports', 'Settings'],
      period: 'Last 30 days',
      kpis: [
        { label: 'Revenue', value: '$128,400', delta: '+12.4%', up: true },
        { label: 'Active users', value: '8,912', delta: '+5.1%', up: true },
        { label: 'Conversion', value: '4.7%', delta: '-0.3%', up: false },
      ],
      chart: 'Revenue trend',
      thisYear: '2026',
      lastYear: '2025',
      months: ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun'],
      peak: '$24,860',
      orders: 'Latest orders',
      people: [
        { initial: 'L', name: 'Lena Hart', time: '2 min ago', amount: '$1,280' },
        { initial: 'M', name: 'Milo Chen', time: '18 min ago', amount: '$560' },
        { initial: 'S', name: 'Sara Ito', time: '1 hr ago', amount: '$3,420' },
        { initial: 'J', name: 'Jon Park', time: '3 hr ago', amount: '$890' },
      ],
    },
  },
  chips: {
    aria: 'Use cases',
    tags: ['Product demos', 'Bug reports', 'Tutorials', 'GIFs for READMEs', 'Design reviews', 'Code walkthroughs', 'Release notes', 'Support replies'],
  },
  features: {
    eyebrow: 'Features',
    title: 'Recording, as simple as it should be',
    shortcut: { title: 'One shortcut', body: '⌥⇧R from anywhere; change it in Settings', start: 'Start recording' },
    clean: { title: 'Only you see the controls', body: "Reel's bar, frame and panels stay out of the video", yours: 'What you see', theirs: 'What they get' },
    trim: { title: 'Trim, then MP4 or GIF', body: 'Drag the handles, pick a format, save to ~/Movies/Reel', alt: "Reel's processing panel with the preview, the trim timeline, MP4 and GIF, and Save" },
    panel: { title: 'A quick panel in the menu bar', body: 'Screen, window or region, and your last three recordings', alt: "Reel's quick panel with Start Recording, the Screen, Window and Region modes and recent recordings" },
    soon: { label: 'Coming soon', zoom: 'Auto-zoom on clicks and zoom markers', issue: 'Issue #3', windows: 'Windows', linux: 'Linux' },
  },
  how: {
    eyebrow: 'How it works',
    title: 'Three steps',
    select: { title: 'Select', body: 'A region, a window or the whole screen, locked to 16:9, 9:16, 1:1 or 4:3 if you like', free: 'Free', record: 'Record' },
    countdown: { title: 'Count down', body: 'A 3 or 5 second countdown; restart or discard from the floating bar', startNow: 'Start now', space: 'Space', cancel: 'Cancel' },
    save: { title: 'Trim and save', body: 'Cut the start and end, then save an MP4 or a GIF', name: 'Region Recording 18:40', save: 'Save', toast: 'Saved to Reel' },
  },
  scenes: {
    eyebrow: 'Use cases',
    title: 'Show it once instead of explaining it twice',
    demo: { title: 'Product demos', body: 'Walk through a new feature in a minute' },
    bug: { title: 'Bug reports', body: 'Record every step and attach the MP4 to the issue', tag: 'Bug', status: 'Open', issue: 'Export button does nothing', file: 'repro-steps.mp4', assignee: 'Milo assigned it to Web', initial: 'M' },
    docs: { title: 'Docs and READMEs', body: 'A short GIF says more than a paragraph', file: 'README.md', heading: 'Quick start', para: 'Drag a region, press Return:' },
    async: { title: 'Async updates', body: 'Five minutes of video, watched when your team has time', channel: 'weekly', initial: 'S', author: 'Sara Ito', time: 'Fri 17:02', clip: 'This week · 03:40' },
  },
  download: {
    eyebrow: 'Download',
    title: 'Get Reel for your Mac',
    tabsAria: 'Choose a platform',
    mac: {
      tab: 'macOS',
      title: 'Reel for Mac',
      cta: 'Download for Mac',
      ctaVersion: 'Download Reel {version}',
      releases: 'Go to GitHub Releases',
      noRelease: 'No release yet: build it from source, or watch the repository for the first one.',
      meta: 'macOS 15 or later · Apple silicon · Apache-2.0',
      source: 'Build from source',
    },
    soon: { windows: 'Windows', linux: 'Linux', title: 'Reel for {platform}', badge: 'Coming soon', meta: 'The recorder sits behind interfaces so each platform can get its own backend.', cta: 'Follow on GitHub' },
  },
  faq: {
    eyebrow: 'FAQ',
    title: 'Questions',
    items: [
      ['Where do my recordings go?', 'Save puts them in ~/Movies/Reel, or a folder you choose in Settings, and shows the file in Finder. Nothing is uploaded anywhere.'],
      ['Does the recording bar end up in the video?', "No. The floating bar, the countdown, the selection overlay and Reel's panels are left out of what is recorded."],
      ['Which Macs does Reel run on?', 'macOS 15 or later on Apple silicon. Windows and Linux are planned.'],
      ['Why does it ask for the Screen Recording permission?', 'macOS needs it to capture the screen. The onboarding on first launch opens System Settings, waits for the switch and restarts Reel when macOS requires it.'],
      ['What can I export?', 'MP4 in H.264, or HEVC where the Mac has it, at 30 or 60 fps; or a GIF at 10, 15 or 24 fps and 25 to 100% of the size.'],
      ['Is it free?', 'Yes. Reel is open source under the Apache-2.0 license and built with NSGo; the code is on GitHub.'],
    ],
  },
  cta: { title: 'Next time, just record it', sub: 'Free and open source. One shortcut to start.', button: 'Download Reel', saved: 'Saved to Reel', gif: '15 fps · 50%' },
  footer: {
    tagline: 'A lightweight screen recorder for macOS, built with NSGo.',
    product: 'Product',
    resources: 'Resources',
    openSource: 'Open source',
    changelog: 'Changelog',
    reportIssue: 'Report an issue',
    source: 'Source code',
    license: 'Apache-2.0 license',
    nsgo: 'NSGo',
    copyright: '© 2026 The Reel authors',
    builtWith: 'Built with NSGo',
  },
  notFound: { title: 'Page not found', body: 'There is nothing at this address.', back: 'Back to Reel' },
}

const zh: Dict = {
  meta: {
    title: 'Reel — 轻量的 macOS 录屏工具',
    description: '录制区域、窗口或整个屏幕，裁剪后保存为 MP4 或 GIF。免费开源，基于 NSGo 构建。',
    ogImageAlt: 'Reel：录屏，从未如此轻松',
  },
  nav: { aria: '主导航', features: '功能', how: '怎么用', download: '下载', faq: '常见问题', cta: '免费下载', langLabel: 'English', langName: '切换到英文', home: 'Reel 首页' },
  hero: {
    badgeTag: '开源',
    badge: 'Apache-2.0 免费开源，代码在 GitHub',
    titleLead: '录屏，从未如此',
    titleHi: '轻松',
    sub: '按 ⌥⇧R，框选区域就开录。裁掉首尾，存成 MP4 或 GIF。无需账号，不上传。',
    primary: '下载 macOS 版',
    secondary: '在 GitHub 查看',
    platforms: { mac: 'macOS 15+ · Apple 芯片', windows: 'Windows', linux: 'Linux', soon: '即将推出' },
    hudAlt: 'Reel 的悬浮录制条：已录时长、停止、重录和丢弃',
    mock: {
      url: 'app.orbit.example/analytics',
      app: 'Orbit',
      menu: ['数据概览', '订单', '客户', '报表', '设置'],
      period: '近 30 天',
      kpis: [
        { label: '本月收入', value: '¥128,400', delta: '+12.4%', up: true },
        { label: '活跃用户', value: '8,912', delta: '+5.1%', up: true },
        { label: '转化率', value: '4.7%', delta: '-0.3%', up: false },
      ],
      chart: '收入趋势',
      thisYear: '2026',
      lastYear: '2025',
      months: ['1月', '2月', '3月', '4月', '5月', '6月'],
      peak: '¥24,860',
      orders: '最新订单',
      people: [
        { initial: '林', name: '林晓', time: '2 分钟前', amount: '¥1,280' },
        { initial: '周', name: '周一鸣', time: '18 分钟前', amount: '¥560' },
        { initial: '陈', name: '陈思远', time: '1 小时前', amount: '¥3,420' },
        { initial: '王', name: '王可', time: '3 小时前', amount: '¥890' },
      ],
    },
  },
  chips: {
    aria: '使用场景',
    tags: ['产品演示', 'Bug 复现', '操作教程', 'README 动图', '设计评审', '代码走查', '版本说明', '客服答疑'],
  },
  features: {
    eyebrow: '功能',
    title: '录屏，本该这么简单',
    shortcut: { title: '一键开录', body: '⌥⇧R，在哪都能录；可在设置里改', start: '开始录制' },
    clean: { title: '控制条只有你看得见', body: 'Reel 的控制条、边框和面板都不会被录进去', yours: '你看到的', theirs: '录出来的' },
    trim: { title: '裁剪后存 MP4 或 GIF', body: '拖动手柄裁掉首尾，选好格式，存到 ~/Movies/Reel', alt: 'Reel 的处理面板：预览、裁剪时间轴、MP4 与 GIF 以及保存按钮' },
    panel: { title: '菜单栏快捷面板', body: '屏幕、窗口或区域，还有最近三段录制', alt: 'Reel 的快捷面板：开始录制、屏幕/窗口/区域模式和最近的录制' },
    soon: { label: '即将推出', zoom: '点击自动放大与放大标记', issue: 'Issue #3', windows: 'Windows', linux: 'Linux' },
  },
  how: {
    eyebrow: '怎么用',
    title: '三步搞定',
    select: { title: '框选', body: '区域、窗口或整个屏幕，可锁定 16:9、9:16、1:1 或 4:3', free: '自由', record: '录制' },
    countdown: { title: '倒数开录', body: '3 或 5 秒倒数；悬浮条上随时重录或丢弃', startNow: '立即开始', space: '空格', cancel: '取消' },
    save: { title: '裁剪保存', body: '裁掉首尾，存成 MP4 或 GIF', name: '区域录制 18:40', save: '保存', toast: '已保存到 Reel' },
  },
  scenes: {
    eyebrow: '场景',
    title: '录一遍，胜过解释两遍',
    demo: { title: '产品演示', body: '新功能走一遍，一分钟讲清楚' },
    bug: { title: 'Bug 复现', body: '录下每一步，把 MP4 直接贴进工单', tag: 'Bug', status: '待处理', issue: '导出按钮点击无响应', file: '复现步骤.mp4', assignee: '周一鸣 指派给 前端组', initial: '周' },
    docs: { title: '文档与 README', body: '一段短 GIF，胜过一大段文字', file: 'README.md', heading: '快速开始', para: '框选区域，按回车：' },
    async: { title: '异步汇报', body: '五分钟讲完，同事有空再看', channel: '周报', initial: '陈', author: '陈思远', time: '周五 17:02', clip: '本周进度 · 03:40' },
  },
  download: {
    eyebrow: '下载',
    title: '装到你的 Mac 上',
    tabsAria: '选择平台',
    mac: {
      tab: 'macOS',
      title: 'Reel for Mac',
      cta: '下载 macOS 版',
      ctaVersion: '下载 Reel {version}',
      releases: '前往 GitHub Releases',
      noRelease: '还没有发布版本：可以从源码构建，或关注仓库等待首个版本。',
      meta: 'macOS 15 及以上 · Apple 芯片 · Apache-2.0',
      source: '从源码构建',
    },
    soon: { windows: 'Windows', linux: 'Linux', title: 'Reel for {platform}', badge: '即将推出', meta: '录制功能都在接口之后，各平台可以接入自己的实现。', cta: '在 GitHub 关注' },
  },
  faq: {
    eyebrow: 'FAQ',
    title: '常见问题',
    items: [
      ['录的视频存在哪？', '保存时存到 ~/Movies/Reel（也可以在设置里换文件夹），并在访达中显示。不会上传到任何地方。'],
      ['悬浮控制条会被录进去吗？', '不会。悬浮条、倒计时、框选遮罩和 Reel 的面板都不会出现在录制画面里。'],
      ['支持哪些 Mac？', 'macOS 15 及以上、Apple 芯片的 Mac。Windows 和 Linux 在计划中。'],
      ['为什么要屏幕录制权限？', 'macOS 录屏必须有这个权限。首次启动的引导会打开系统设置、等你打开开关，并在 macOS 需要时自动重启 Reel。'],
      ['能导出什么格式？', 'MP4（H.264，Mac 支持时也可选 HEVC），30 或 60 fps；或者 GIF，10、15 或 24 fps，尺寸 25% 到 100%。'],
      ['收费吗？', '免费。Reel 以 Apache-2.0 协议开源，基于 NSGo 构建，代码在 GitHub。'],
    ],
  },
  cta: { title: '下一次，直接录给对方看', sub: '免费开源，一个快捷键就开录', button: '免费下载 Reel', saved: '已保存到 Reel', gif: '15 fps · 50%' },
  footer: {
    tagline: '轻量的 macOS 录屏工具，基于 NSGo 构建。',
    product: '产品',
    resources: '资源',
    openSource: '开源',
    changelog: '更新日志',
    reportIssue: '反馈问题',
    source: '源代码',
    license: 'Apache-2.0 协议',
    nsgo: 'NSGo',
    copyright: '© 2026 Reel 作者',
    builtWith: '基于 NSGo 构建',
  },
  notFound: { title: '页面不存在', body: '这个地址什么也没有。', back: '回到 Reel' },
}

export const DICTS: Record<Lang, Dict> = { en, zh }

export function langFromPath(pathname: string): Lang {
  return pathname === '/zh' || pathname.startsWith('/zh/') ? 'zh' : 'en'
}
