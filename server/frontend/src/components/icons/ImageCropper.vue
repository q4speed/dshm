<script setup lang="ts">
import { onMounted, onBeforeUnmount, ref, shallowRef, useId } from 'vue'
import { CloudUpload } from 'lucide-vue-next'
import ActionButton from '@/components/actions/ActionButton.vue'

const props = defineProps<{ initial?: string }>()
const scaleId = useId()
const size = 256
const input = ref<HTMLInputElement>()
const canvas = ref<HTMLCanvasElement>()
const preview = ref<HTMLCanvasElement>()
const image = shallowRef<HTMLImageElement>()
const zoom = ref(100)
const error = ref('')
const ready = ref(false)
const dragging = ref(false)
let revision = 0
let x = 0,
  y = 0

// Start with the whole logo visible. The checkerboard is CSS only, so padding stays transparent.
function draw() {
  const img = image.value
  const ctx = canvas.value?.getContext('2d')
  const small = preview.value?.getContext('2d')
  if (!img || !ctx || !small) return
  const ratio = ((size / Math.max(img.naturalWidth, img.naturalHeight)) * zoom.value) / 100
  const w = img.naturalWidth * ratio
  const h = img.naturalHeight * ratio
  const clamp = (pos: number, side: number) => {
    const limit = Math.abs(side - size) / 2
    return Math.max(-limit, Math.min(limit, pos))
  }
  x = clamp(x, w)
  y = clamp(y, h)
  ctx.clearRect(0, 0, size, size)
  ctx.imageSmoothingQuality = 'high'
  ctx.drawImage(img, (size - w) / 2 + x, (size - h) / 2 + y, w, h)
  small.clearRect(0, 0, 48, 48)
  small.imageSmoothingQuality = 'high'
  small.drawImage(ctx.canvas, 0, 0, 48, 48)
}

function reset() {
  x = y = 0
  zoom.value = 100
  draw()
}
function scale(e: Event) {
  const value = (e.target as HTMLInputElement).valueAsNumber
  x *= value / zoom.value
  y *= value / zoom.value
  zoom.value = value
  draw()
}
function pan(e: PointerEvent) {
  const target = e.currentTarget as HTMLCanvasElement
  if (!e.isPrimary || e.button !== 0) return
  target.setPointerCapture(e.pointerId)
  const unit = size / target.getBoundingClientRect().width
  let previousX = e.clientX,
    previousY = e.clientY
  target.onpointermove = (move) => {
    if (move.pointerId !== e.pointerId) return
    x += (move.clientX - previousX) * unit
    y += (move.clientY - previousY) * unit
    previousX = move.clientX
    previousY = move.clientY
    draw()
  }
  target.onlostpointercapture = () => {
    target.onpointermove = null
  }
}
function nudge(e: KeyboardEvent) {
  const steps: Record<string, [number, number]> = {
    ArrowUp: [0, -1],
    ArrowDown: [0, 1],
    ArrowRight: [1, 0],
    ArrowLeft: [-1, 0],
  }
  if (!steps[e.key]) return
  e.preventDefault()
  const [dx, dy] = steps[e.key]!
  x += dx * (e.shiftKey ? 10 : 1)
  y += dy * (e.shiftKey ? 10 : 1)
  draw()
}

async function load(source: File | string) {
  const current = ++revision
  error.value = ''
  ready.value = false
  let url = ''
  try {
    if (typeof source !== 'string') {
      if (source.size > 1024 * 1024) throw Error('图片大小不能超过 1 MB')
      const head = new Uint8Array(await source.slice(0, 12).arrayBuffer())
      const bytes = String.fromCharCode(...head)
      const png = bytes.startsWith('\x89PNG\r\n\x1a\n')
      const jpg = bytes.startsWith('\xff\xd8\xff')
      const webp = bytes.startsWith('RIFF') && bytes.slice(8) === 'WEBP'
      if (!png && !jpg && !webp) throw Error('请选择 PNG、JPG 或 WebP 图片')
      url = URL.createObjectURL(source)
    } else {
      url = source
    }
    const img = new Image()
    img.src = url
    await img.decode()
    if (revision !== current) return
    image.value = img
    reset()
    ready.value = true
  } catch (e) {
    if (revision !== current) return
    image.value = undefined
    error.value =
      e instanceof Error && !(e instanceof DOMException) ? e.message : '图片无法读取，请重新选择'
  } finally {
    if (typeof source !== 'string' && url) URL.revokeObjectURL(url)
  }
}
function choose(files: FileList | null | undefined) {
  dragging.value = false
  if (files?.[0]) load(files[0])
  if (input.value) input.value.value = ''
}
function exportPng() {
  if (ready.value) return canvas.value?.toDataURL('image/png')
}
onMounted(() => {
  if (props.initial) load(props.initial)
})
onBeforeUnmount(() => {
  revision++
})
defineExpose({ ready, exportPng })
</script>

<template>
  <div
    class="upload-pane"
    :class="{ dragging }"
    @dragover.prevent="dragging = true"
    @dragleave.self="dragging = false"
    @drop.prevent="choose($event.dataTransfer?.files)"
  >
    <input
      ref="input"
      hidden
      type="file"
      accept=".png,.jpg,.jpeg,.webp"
      @change="choose(input?.files)"
    />
    <button v-if="!image" type="button" class="drop-target" @click="input?.click()">
      <CloudUpload :size="38" :stroke-width="1.5" />
      <span>
        <span class="link">点击上传</span>
        或将图片拖到此处
      </span>
      <small>支持 PNG、JPG、WebP，最大 1 MB</small>
    </button>
    <div v-show="image" class="crop-layout">
      <canvas
        ref="canvas"
        class="crop-area"
        :width="size"
        :height="size"
        tabindex="0"
        aria-label="裁剪图标，拖动图片或使用方向键调整位置"
        @pointerdown="pan"
        @keydown="nudge"
      />
      <div class="crop-controls">
        <div class="thumbnail">
          <canvas ref="preview" width="48" height="48" />
          预览
        </div>
        <label :for="scaleId">
          缩放
          <span>{{ zoom }}%</span>
        </label>
        <input
          :id="scaleId"
          type="range"
          :value="zoom"
          min="100"
          max="400"
          step="1"
          @input="scale"
        />
        <div class="edit-links">
          <ActionButton kind="link" label="重新选择" @click="input?.click()" />
          <ActionButton kind="link" label="重置裁剪" @click="reset" />
        </div>
      </div>
    </div>
    <p v-if="error" role="alert">{{ error }}</p>
    <p class="crop-note">拖动或缩放图片调整位置，裁剪为 256 × 256 像素，保留透明区域。</p>
  </div>
</template>

<style scoped>
.upload-pane {
  padding-top: 4px;
}
.drop-target {
  display: flex;
  gap: 10px;
  flex-direction: column;
  justify-content: center;
  align-items: center;
  width: 100%;
  min-height: 246px;
  border: 1px dashed #bbc9dd;
  border-radius: 10px;
  color: var(--text);
  background: #f9fbfe;
}
.drop-target svg {
  color: var(--primary);
  margin-bottom: 4px;
}
.drop-target:hover,
.dragging .drop-target {
  border-color: var(--primary);
  background: var(--tint);
}
.dragging .crop-layout {
  outline: 2px dashed var(--primary);
  outline-offset: 4px;
}
.dragging > * {
  pointer-events: none;
}
.crop-layout {
  display: grid;
  grid-template-columns: minmax(0, 256px) minmax(148px, 1fr);
  gap: 24px;
  align-items: center;
}
.crop-area {
  width: 100%;
  aspect-ratio: 1;
  height: auto;
  border-radius: 4px;
  outline: 1px solid var(--line);
  background: repeating-conic-gradient(#eef1f6 0% 25%, white 0% 50%) 50% / 20px 20px;
  cursor: grab;
  touch-action: none;
}
.crop-area:focus-visible {
  outline: 2px solid var(--primary);
}
.crop-area:active {
  cursor: grabbing;
}
.thumbnail {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-bottom: 24px;
}
.thumbnail canvas {
  border-radius: 26%;
  box-shadow: 0 0 0 1px var(--line);
}
.edit-links,
label {
  display: flex;
  justify-content: space-between;
  gap: 8px;
}
input[type='range'] {
  width: 100%;
  margin: 10px 0 16px;
  accent-color: var(--primary);
  cursor: pointer;
}
small,
.crop-note {
  color: var(--muted);
  font-size: 13px;
  line-height: 1.6;
}
.crop-note,
[role='alert'] {
  margin-top: 14px;
}
[role='alert'] {
  color: var(--danger);
}
@media (max-width: 470px) {
  .crop-layout {
    grid-template-columns: 1fr;
    gap: 16px;
  }
  .crop-area {
    max-width: 212px;
    justify-self: center;
  }
  .crop-controls {
    display: grid;
    grid-template-columns: auto 1fr;
    column-gap: 18px;
  }
  .thumbnail {
    grid-row: span 3;
    margin: 0;
    flex-direction: column;
    gap: 4px;
  }
  input[type='range'] {
    margin: 6px 0;
  }
}
</style>
