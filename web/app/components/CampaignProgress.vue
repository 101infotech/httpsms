<script setup lang="ts">
import type { EntitiesBulkMessage } from '~~/shared/types/api'
import {
  campaignSegments,
  campaignSegmentPercent,
  campaignTotal,
} from '~/utils/campaign'

const props = defineProps<{ campaign: EntitiesBulkMessage }>()

const total = computed(() => campaignTotal(props.campaign))
const segments = computed(() => campaignSegments(props.campaign))

function width(count: number): string {
  return `${campaignSegmentPercent(count, total.value)}%`
}
</script>

<template>
  <div class="campaign-progress">
    <div
      class="campaign-progress__bar"
      :class="{ 'campaign-progress__bar--empty': total === 0 }"
      role="img"
      :aria-label="`${total} messages`"
    >
      <span
        v-for="segment in segments.filter((item) => item.count > 0)"
        :key="segment.key"
        class="campaign-progress__segment"
        :class="`campaign-progress__segment--${segment.key}`"
        :style="{ width: width(segment.count) }"
        :title="`${segment.label}: ${segment.count}`"
      />
    </div>

    <div class="campaign-progress__legend">
      <span
        v-for="segment in segments"
        :key="segment.key"
        class="campaign-progress__legend-item"
      >
        <span
          class="campaign-progress__dot"
          :class="`campaign-progress__segment--${segment.key}`"
        />
        {{ segment.label }}
        <strong>{{ segment.count }}</strong>
      </span>
      <span class="campaign-progress__legend-item campaign-progress__total">
        {{ total }} total
      </span>
    </div>
  </div>
</template>

<style lang="scss" scoped>
.campaign-progress__bar {
  display: flex;
  width: 100%;
  height: 10px;
  overflow: hidden;
  border-radius: 999px;
  background: var(--sg-line);
}

.campaign-progress__segment {
  display: block;
  height: 100%;
  min-width: 0;
}

.campaign-progress__segment--delivered {
  background: rgb(var(--v-theme-success));
}

.campaign-progress__segment--sent {
  background: rgb(var(--v-theme-primary));
}

.campaign-progress__segment--waiting {
  background: rgb(var(--v-theme-gold));
}

.campaign-progress__segment--failed {
  background: rgb(var(--v-theme-error));
}

.campaign-progress__legend {
  display: flex;
  flex-wrap: wrap;
  gap: 8px 18px;
  margin-top: 10px;
  color: var(--sg-muted);
  font-size: 12px;
  font-weight: 700;
}

.campaign-progress__legend-item {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.campaign-progress__legend-item strong {
  color: var(--sg-ink);
  font-weight: 800;
}

.campaign-progress__dot {
  width: 9px;
  height: 9px;
  border-radius: 50%;
}

.campaign-progress__total {
  margin-left: auto;
  color: var(--sg-ink);
}
</style>
