import { useEffect, useState } from 'react'

export type ThemeSetting = 'dark' | 'light' | 'system'

/** Applies the theme setting to <html> and returns the resolved theme. */
export function useApplyTheme(setting: ThemeSetting | undefined): 'dark' | 'light' {
  const [systemDark, setSystemDark] = useState(() => window.matchMedia('(prefers-color-scheme: dark)').matches)

  useEffect(() => {
    const mq = window.matchMedia('(prefers-color-scheme: dark)')
    const onChange = (e: MediaQueryListEvent) => setSystemDark(e.matches)
    mq.addEventListener('change', onChange)
    return () => mq.removeEventListener('change', onChange)
  }, [])

  const resolved = setting === 'light' ? 'light' : setting === 'system' ? (systemDark ? 'dark' : 'light') : 'dark'

  useEffect(() => {
    document.documentElement.classList.toggle('dark', resolved === 'dark')
  }, [resolved])

  return resolved
}
