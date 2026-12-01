export interface Card {
  title: string
  body: string
}

export interface Dict {
  meta: { title: string; description: string; ogImageAlt: string }
  nav: { aria: string; features: string; how: string; download: string; faq: string; cta: string; home: string; language: string }
  // The first-visit hint, written in this language and shown to visitors whose browser prefers it while they read another language.
  langHint: { text: string; switch: string; dismiss: string }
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
