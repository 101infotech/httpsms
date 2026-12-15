// Light / dark / follow-the-system theme choice for the dashboard.
// The choice is kept in localStorage per browser; "system" tracks the
// operating system setting live through prefers-color-scheme.
import { useTheme } from 'vuetify'

export type ThemePreference = 'light' | 'dark' | 'system'

export const LIGHT_THEME = 'saubhagya'
export const DARK_THEME = 'saubhagya-dark'

const STORAGE_KEY = 'sg-theme'

function readStored(): ThemePreference {
  try {
    const value = localStorage.getItem(STORAGE_KEY)
    if (value === 'light' || value === 'dark' || value === 'system') {
      return value
    }
  } catch {
    // Storage can be unavailable (private mode); fall back to the system.
  }
  return 'system'
}

let mediaQuery: MediaQueryList | null = null

export function useThemePreference() {
  const theme = useTheme()
  const preference = useState<ThemePreference>('sg-theme-preference', () =>
    import.meta.client ? readStored() : 'system',
  )

  const systemPrefersDark = () =>
    import.meta.client &&
    window.matchMedia('(prefers-color-scheme: dark)').matches

  const isDark = computed(() => theme.global.current.value.dark)

  function apply() {
    const dark =
      preference.value === 'dark' ||
      (preference.value === 'system' && systemPrefersDark())
    theme.change(dark ? DARK_THEME : LIGHT_THEME)
    if (import.meta.client) {
      // Native controls (scrollbars, date pickers) follow this too.
      document.documentElement.style.colorScheme = dark ? 'dark' : 'light'
    }
  }

  function setPreference(value: ThemePreference) {
    preference.value = value
    try {
      localStorage.setItem(STORAGE_KEY, value)
    } catch {
      // The choice still applies for this visit.
    }
    apply()
  }

  // Call once at app start-up.
  function init() {
    if (!import.meta.client) return
    apply()
    if (!mediaQuery) {
      mediaQuery = window.matchMedia('(prefers-color-scheme: dark)')
      mediaQuery.addEventListener('change', () => {
        if (preference.value === 'system') apply()
      })
    }
  }

  return { preference, isDark, setPreference, init }
}
