import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import {
  clearCertificate,
  getSignSettings,
  importCertificate,
  saveSignEnabled,
} from '@/api/endpoints'
import type { CertStatus, SignSettings } from '@/api/types'

/**
 * 签名打包：全局开关 + 本地开发者证书。
 *
 * 开关存在后端（state.json，打包是后端发起的，必须由它说了算）；证书由 fnpack
 * 自己保管在 `$HOME/.config/fnpack/certificates/`，这里只缓存 `cert status` 的
 * 解析结果给界面看。
 *
 * 「没有证书时提醒一次」是纯浏览器偏好：它只影响这台浏览器要不要在启动后弹提示，
 * 不影响打包，所以记在 localStorage（`fpkstudio.certHint`，默认开启）。
 */
const HINT_KEY = 'fpkstudio.certHint'

function readHint(): boolean {
  return window.localStorage.getItem(HINT_KEY) !== 'off'
}

export const useSigningStore = defineStore('signing', () => {
  const enabled = ref(false)
  const cert = ref<CertStatus | null>(null)
  const loading = ref(false)
  const saving = ref(false)
  const importing = ref(false)
  const clearing = ref(false)
  /** 已经成功拉过一次状态；`load()` 默认不重复起 fnpack 进程。 */
  const loaded = ref(false)
  /** 无证书时的启动提示是否开启（浏览器本地偏好）。 */
  const hintEnabled = ref(readHint())
  /** 正在飞的那次请求：并发调用 `load()` 要等同一份结果，不能直接返回空。 */
  let inflight: Promise<void> | null = null

  /** 现在真的能签名：开关开着 + 证书可用。 */
  const valid = computed(() => cert.value?.valid === true)
  const expired = computed(() => cert.value?.expired === true)

  function apply(res: SignSettings) {
    enabled.value = res.enabled
    cert.value = res.cert
    loaded.value = true
  }

  /**
   * 拉一次签名状态。失败时抛给调用方：启动提示那边静默吞掉，设置弹窗里要显示原因。
   */
  async function load(force = false): Promise<void> {
    if (loaded.value && !force) return
    if (inflight) return inflight
    inflight = (async () => {
      loading.value = true
      try {
        apply(await getSignSettings())
      } finally {
        loading.value = false
        inflight = null
      }
    })()
    return inflight
  }

  /** 切换开关。先乐观地翻过去，保存失败再翻回来——开关卡住不动比报错更让人困惑。 */
  async function setEnabled(next: boolean): Promise<void> {
    const prev = enabled.value
    enabled.value = next
    saving.value = true
    try {
      apply(await saveSignEnabled(next))
    } catch (e) {
      enabled.value = prev
      throw e
    } finally {
      saving.value = false
    }
  }

  /** 导入 / 更新证书。成功之后证书状态以响应里的那一份为准。 */
  async function importCert(key: File, crt: File): Promise<void> {
    importing.value = true
    try {
      apply(await importCertificate(key, crt))
    } finally {
      importing.value = false
    }
  }

  /** 清除本地证书与私钥。成功之后状态回到「未导入」。 */
  async function clearCert(): Promise<void> {
    clearing.value = true
    try {
      apply(await clearCertificate())
    } finally {
      clearing.value = false
    }
  }

  function setHintEnabled(on: boolean) {
    hintEnabled.value = on
    window.localStorage.setItem(HINT_KEY, on ? 'on' : 'off')
  }

  return {
    enabled,
    cert,
    loading,
    saving,
    importing,
    clearing,
    loaded,
    hintEnabled,
    valid,
    expired,
    load,
    setEnabled,
    importCert,
    clearCert,
    setHintEnabled,
  }
})
