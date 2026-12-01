import { useEffect, useState } from 'react'

// Seconds since mount, paused while the tab is hidden; drives the live timers in the mock-ups.
export function useTicker(): number {
  const [sec, setSec] = useState(0)
  useEffect(() => {
    const id = window.setInterval(() => {
      if (!document.hidden) setSec((s) => s + 1)
    }, 1000)
    return () => window.clearInterval(id)
  }, [])
  return sec
}

export function clock(sec: number): string {
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${pad(Math.floor(sec / 60))}:${pad(sec % 60)}`
}
