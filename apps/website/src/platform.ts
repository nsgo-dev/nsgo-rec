import { useEffect, useState } from 'react'

export type Platform = 'mac' | 'windows' | 'linux'
export const PLATFORMS: readonly Platform[] = ['mac', 'windows', 'linux']

// The desktop the visitor browses from, or null for a phone, a tablet, ChromeOS or anything unknown.
function detectPlatform(): Platform | null {
  const nav = navigator as Navigator & { userAgentData?: { platform?: string } }
  const ua = nav.userAgent
  if (/android|iphone|ipad|ipod|cros/i.test(ua)) return null
  const p = nav.userAgentData?.platform || ua
  if (/windows/i.test(p)) return 'windows'
  if (/linux|x11/i.test(p)) return 'linux'
  if (/mac/i.test(p)) return 'mac'
  return null
}

// The prerendered HTML is for a Mac; in the browser the visitor's own desktop replaces it once mounted.
export function useVisitorPlatform(): Platform {
  const [platform, setPlatform] = useState<Platform>('mac')
  useEffect(() => {
    const detected = detectPlatform()
    if (detected) setPlatform(detected)
  }, [])
  return platform
}
