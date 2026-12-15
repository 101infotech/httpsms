<script setup lang="ts">
// Three-way Light / Dark / System switch for the dashboard theme.
import { mdiWeatherSunny, mdiWeatherNight, mdiThemeLightDark } from '@mdi/js'
import type { ThemePreference } from '~/composables/useThemePreference'

const { preference, setPreference } = useThemePreference()

const options: { value: ThemePreference; label: string; icon: string }[] = [
  { value: 'light', label: 'Light', icon: mdiWeatherSunny },
  { value: 'dark', label: 'Dark', icon: mdiWeatherNight },
  { value: 'system', label: 'System', icon: mdiThemeLightDark },
]
</script>

<template>
  <div class="sg-theme-toggle" role="radiogroup" aria-label="Theme">
    <button
      v-for="option in options"
      :key="option.value"
      type="button"
      role="radio"
      class="sg-theme-toggle__option"
      :class="{ 'sg-theme-toggle__option--on': preference === option.value }"
      :aria-checked="preference === option.value"
      @click.stop="setPreference(option.value)"
    >
      <VIcon :icon="option.icon" size="18" />
      <span>{{ option.label }}</span>
    </button>
  </div>
</template>

<style lang="scss" scoped>
.sg-theme-toggle {
  display: inline-flex;
  gap: 4px;
  padding: 4px;
  border-radius: 999px;
  background: var(--sg-canvas);
  box-shadow: inset 0 0 0 1px var(--sg-line);
}

.sg-theme-toggle__option {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 34px;
  padding: 0 12px;
  border: none;
  border-radius: 999px;
  background: none;
  color: var(--sg-muted);
  font-size: 13px;
  font-weight: 700;
  cursor: pointer;
  transition:
    background-color 0.15s ease,
    color 0.15s ease;

  &:hover {
    color: var(--sg-ink);
  }

  &:focus-visible {
    outline: 2px solid var(--sg-primary);
    outline-offset: 2px;
  }

  &--on,
  &--on:hover {
    background: var(--sg-surface);
    color: var(--sg-primary);
    box-shadow: var(--sg-shadow-sm);
  }
}
</style>
