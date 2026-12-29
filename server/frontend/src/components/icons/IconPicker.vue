<script setup lang="ts">
import { computed, ref } from 'vue'
import { ElDialog } from 'element-plus'
import { Check } from 'lucide-vue-next'
import ActionButton from '@/components/actions/ActionButton.vue'
import TabLine from '@/components/data/TabLine.vue'
import DisplayIcon from './DisplayIcon.vue'
import ImageCropper from './ImageCropper.vue'
import { glyphs, palette, type IconValue, type Preset } from './catalog'

defineOptions({ inheritAttrs: false })
const model = defineModel<IconValue>()
const props = defineProps<{ fallback: Preset }>()
const visible = ref(false)
const tab = ref('')
const preset = ref<Preset>({ ...props.fallback })
const color = computed(() => palette[preset.value.color])
const cropper = ref<InstanceType<typeof ImageCropper>>()
const uploading = computed(() => tab.value === '上传图标')

function open() {
  const value = model.value ?? props.fallback
  preset.value = { ...(value.type === 'preset' ? value : props.fallback) }
  tab.value = value.type === 'upload' ? '上传图标' : '内置图标'
  visible.value = true
}
function restore() {
  tab.value = '内置图标'
  preset.value = { ...props.fallback }
}
function confirm() {
  if (uploading.value) {
    const src = cropper.value?.exportPng()
    if (!src) return
    model.value = { type: 'upload', src }
  } else {
    const { name, color } = preset.value
    model.value =
      name === props.fallback.name && color === props.fallback.color
        ? undefined
        : { ...preset.value }
  }
  visible.value = false
}
</script>

<template>
  <button
    aria-label="选择图标"
    v-bind="$attrs"
    type="button"
    class="picker-trigger"
    aria-haspopup="dialog"
    @click="open"
  >
    <DisplayIcon :value="model ?? fallback" />
    <span class="link">选择图标</span>
  </button>
  <ElDialog
    v-model="visible"
    title="选择图标"
    width="min(518px,94vw)"
    class="panel-dialog"
    append-to-body
    align-center
    destroy-on-close
    :close-on-click-modal="false"
  >
    <TabLine v-model="tab" :labels="['内置图标', '上传图标']" />
    <div v-show="!uploading">
      <div class="color-row">
        <DisplayIcon :value="preset" />
        <div>
          <div class="palette-label">背景颜色</div>
          <div class="swatches" role="group" aria-label="背景颜色">
            <button
              v-for="(item, key) in palette"
              :key="key"
              type="button"
              :title="item.label"
              :aria-label="item.label"
              :aria-pressed="key === preset.color"
              :style="{ backgroundColor: item.fg }"
              @click="preset.color = key"
            >
              <Check v-if="key === preset.color" :size="16" :stroke-width="3" />
            </button>
          </div>
        </div>
      </div>
      <div
        class="glyph-grid"
        role="group"
        aria-label="图标"
        :style="{ '--glyph-ink': color.fg, '--glyph-tint': color.bg }"
      >
        <button
          v-for="(item, key) in glyphs"
          :key="key"
          type="button"
          :title="item.label"
          :aria-label="item.label"
          :aria-pressed="key === preset.name"
          @click="preset.name = key"
        >
          <component :is="item.icon" :size="22" :stroke-width="1.75" />
        </button>
      </div>
    </div>
    <ImageCropper
      v-show="uploading"
      ref="cropper"
      :initial="model?.type === 'upload' ? model.src : undefined"
    />
    <template #footer>
      <ActionButton class="restore-icon" kind="link" label="恢复默认" @click="restore" />
      <ActionButton label="取消" @click="visible = false" />
      <ActionButton
        label="确定"
        kind="primary"
        :disabled="uploading && !cropper?.ready"
        @click="confirm"
      />
    </template>
  </ElDialog>
</template>

<style scoped>
.picker-trigger {
  display: flex;
  align-items: center;
  gap: 12px;
  justify-self: start;
}
.picker-trigger:hover .link {
  text-decoration: underline;
}
.color-row {
  --icon-size: 60px;
  display: flex;
  align-items: center;
  gap: 20px;
  margin: 20px 0;
}
.palette-label {
  margin-bottom: 8px;
  font-weight: 500;
  color: var(--text);
}
.swatches {
  display: flex;
  gap: clamp(8px, 2.8vw, 14px);
  flex-wrap: wrap;
}
.swatches button,
.glyph-grid button {
  display: grid;
  place-items: center;
}
.swatches button {
  height: 26px;
  width: 26px;
  color: white;
  border-radius: 50%;
}
.swatches button[aria-pressed='true'],
.swatches button:hover {
  box-shadow:
    0 0 0 2px white,
    0 0 0 3px var(--muted);
}
.glyph-grid {
  display: grid;
  gap: 10px;
  grid-template-columns: repeat(8, minmax(0, 1fr));
}
.glyph-grid button {
  color: #52617d;
  border: 1px solid var(--line);
  aspect-ratio: 1;
  border-radius: 10px;
}
.glyph-grid button:hover,
.glyph-grid button[aria-pressed='true'] {
  color: var(--glyph-ink);
  background: var(--glyph-tint);
  border-color: currentColor;
}
.glyph-grid button[aria-pressed='true'] {
  box-shadow: inset 0 0 0 1px currentColor;
}
.restore-icon {
  margin-right: auto;
}

@media (max-width: 510px) {
  .color-row {
    --icon-size: 48px;
    gap: 14px;
  }
  .swatches {
    gap: 9px;
  }
  .swatches button {
    height: 24px;
    width: 24px;
  }
  .glyph-grid {
    gap: 6px;
  }
  .glyph-grid svg {
    width: 60%;
    height: 60%;
  }
}
@media (max-width: 384px) {
  .swatches {
    display: grid;
    grid-template-columns: repeat(4, 24px);
  }
  .glyph-grid {
    grid-template-columns: repeat(6, minmax(0, 1fr));
  }
}
</style>
