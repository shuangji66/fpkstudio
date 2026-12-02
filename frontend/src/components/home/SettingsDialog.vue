<template>
  <el-dialog
    v-model="open"
    :title="t('settings.title')"
    class="app-dialog app-dialog-auto"
    modal-class="app-modal"
    :width="layout.isMobile ? '95%' : '640px'"
    body-class="thin-scroll"
    align-center
    lock-scroll
    append-to-body
    @open="onOpen"
  >
    <div class="flex flex-col gap-5 pr-3">
      <!--
        主题 / 语言 / 界面形态：三项并排一行，各自「标题一行、一个按钮一行」。
        每项只有一个循环按钮——点一下切到下一个值，按钮上写当前值；三档的全部
        取值循环，不再排三个按钮（三行各三格太占地方，也容易看成三组独立开关）。
      -->
      <div class="grid grid-cols-3 gap-3">
        <section class="min-w-0">
          <p class="mb-2 truncate text-sm font-medium text-slate-500 dark:text-slate-400">
            {{ t('settings.theme.title') }}
          </p>
          <el-button size="default" class="w-full" @click="cycleTheme">
            {{ t(`settings.theme.${theme.mode}`) }}
          </el-button>
        </section>

        <section class="min-w-0">
          <p class="mb-2 truncate text-sm font-medium text-slate-500 dark:text-slate-400">
            {{ t('settings.locale.title') }}
          </p>
          <el-button size="default" class="w-full" @click="cycleLocale">
            {{ t(localeLabelKey) }}
          </el-button>
        </section>

        <section class="min-w-0">
          <p class="mb-2 truncate text-sm font-medium text-slate-500 dark:text-slate-400">
            {{ t('settings.layout.title') }}
          </p>
          <el-button size="default" class="w-full" @click="cycleLayout">
            {{ t(`settings.layout.${layout.mode}`) }}
          </el-button>
        </section>
      </div>

      <!-- 目录设置 -->
      <section>
        <div class="mb-2 flex items-center gap-2">
          <p class="text-sm font-medium text-slate-500 dark:text-slate-400">{{ t('settings.dirs.title') }}</p>
          <span class="flex-1" />
          <span
            v-if="info && !info.trim.available"
            class="text-sm text-amber-600 dark:text-amber-400"
          >
            {{ info.trim.message }}
          </span>
        </div>

        <div class="flex flex-col gap-3">
          <DirSlot
            slot="projectRoot"
            :path="info?.dirs.projectRoot ?? ''"
            :from-user="info?.dirs.projectRootFromUser ?? false"
            :default-path="info?.dirs.defaultProjectRoot ?? ''"
            :semantic="semanticOf('projectRoot')"
            :busy="busy"
            :pick-disabled="busy || !hostAvailable"
            :pick-title="hostAvailable ? '' : t('trim.error.hostUnavailable')"
            :can-open-folder="canOpenFolder(info?.dirs.projectRoot)"
            @pick="pick('projectRoot')"
            @clear="clear('projectRoot')"
            @open-folder="openFolder(info?.dirs.projectRoot)"
          />
          <DirSlot
            slot="outputDir"
            :path="info?.dirs.outputDir ?? ''"
            :from-user="info?.dirs.outputDirFromUser ?? false"
            :default-path="info?.dirs.defaultOutputDir ?? ''"
            :env-ignored="info?.dirs.outputEnvIgnored ?? false"
            :semantic="semanticOf('outputDir')"
            :busy="busy"
            :pick-disabled="busy || !hostAvailable"
            :pick-title="hostAvailable ? '' : t('trim.error.hostUnavailable')"
            :can-open-folder="canOpenFolder(info?.dirs.outputDir)"
            @pick="pick('outputDir')"
            @clear="clear('outputDir')"
            @open-folder="openFolder(info?.dirs.outputDir)"
          />
        </div>

        <p
          v-if="semanticsError"
          class="mt-2 text-sm leading-relaxed text-amber-600 dark:text-amber-400"
        >
          {{ t('settings.dirs.semanticFailed', { error: semanticsError }) }}
        </p>
      </section>

      <!--
        签名打包：开关控制 `fnpack build` 是否自动签名；证书由 fnpack 自己保管，
        这里只展示 `fnpack cert status` 的结果并提供导入入口。
      -->
      <section class="border-t border-slate-200 pt-3 dark:border-slate-700">
        <div class="flex items-center gap-2">
          <p class="text-sm font-medium text-slate-500 dark:text-slate-400">
            {{ t('settings.sign.title') }}
          </p>
          <span class="flex-1" />
          <el-switch
            :model-value="signing.enabled"
            :loading="signing.saving"
            :disabled="signing.saving"
            @change="onToggleSign"
          />
        </div>
        <p class="mt-1 text-sm leading-relaxed text-slate-500 dark:text-slate-400">
          {{ t('settings.sign.desc') }}
        </p>
        <p
          v-if="!signing.enabled"
          class="mt-1 text-sm leading-relaxed text-amber-600 dark:text-amber-400"
        >
          {{ t('settings.sign.nosignHint') }}
        </p>

        <div class="mt-3 rounded-lg border border-slate-200 p-3 dark:border-slate-700">
          <div class="flex flex-wrap items-center gap-2">
            <span class="text-sm font-medium text-slate-600 dark:text-slate-300">
              {{ t('settings.sign.cert.title') }}
            </span>
            <el-tag class="text-sm" :type="certTagType" effect="plain">{{ certTagText }}</el-tag>
            <span class="flex-1" />
            <!--
              「没有证书」的启动提示只影响这台浏览器，记在 localStorage；放在证书这一组
              里是因为它说的就是这张证书。
            -->
            <div class="flex items-center gap-2">
              <span class="text-sm text-slate-500 dark:text-slate-400">
                {{ t('settings.sign.hint') }}
              </span>
              <el-switch v-model="hintEnabled" />
            </div>
          </div>

          <div
            v-if="signing.cert?.configured"
            class="mt-2 grid grid-cols-1 gap-x-4 gap-y-1 text-sm sm:grid-cols-2"
          >
            <div class="flex min-w-0 gap-2">
              <span class="shrink-0 text-slate-500 dark:text-slate-400">
                {{ t('settings.sign.cert.subject') }}
              </span>
              <span class="mono min-w-0 break-all text-slate-700 dark:text-slate-200">
                {{ subjectText }}
              </span>
            </div>
            <div class="flex min-w-0 gap-2">
              <span class="shrink-0 text-slate-500 dark:text-slate-400">
                {{ t('settings.sign.cert.issuer') }}
              </span>
              <span class="mono min-w-0 break-all text-slate-700 dark:text-slate-200">
                {{ signing.cert.issuerCN || '—' }}
              </span>
            </div>
            <div class="flex min-w-0 gap-2">
              <span class="shrink-0 text-slate-500 dark:text-slate-400">
                {{ t('settings.sign.cert.validity') }}
              </span>
              <span
                class="mono min-w-0 break-all"
                :class="
                  signing.cert.expired
                    ? 'text-amber-600 dark:text-amber-400'
                    : 'text-slate-700 dark:text-slate-200'
                "
              >
                {{ validityText }}
              </span>
            </div>
            <div class="flex min-w-0 gap-2 sm:col-span-2">
              <span class="shrink-0 text-slate-500 dark:text-slate-400">
                {{ t('settings.sign.cert.fingerprint') }}
              </span>
              <!-- 指纹默认打码，点一下才显示；长值要能折行。 -->
              <button
                type="button"
                class="mono flex min-w-0 flex-1 items-start gap-1 break-all text-left text-slate-700 dark:text-slate-200"
                :title="fingerprintToggleTitle"
                :aria-label="fingerprintToggleTitle"
                @click="fingerprintVisible = !fingerprintVisible"
              >
                <span class="min-w-0 break-all">
                  {{ fingerprintVisible ? signing.cert.fingerprint || '—' : maskedFingerprint }}
                </span>
                <el-icon class="mt-0.5 shrink-0 text-slate-400 dark:text-slate-500">
                  <Hide v-if="fingerprintVisible" />
                  <View v-else />
                </el-icon>
              </button>
            </div>
          </div>
          <p v-else class="mt-2 text-sm leading-relaxed text-slate-500 dark:text-slate-400">
            {{ signing.cert?.message || t('settings.sign.cert.none') }}
          </p>

          <!--
            导入走浏览器上传：浏览器拿不到本机绝对路径，上传让独立浏览器页面也能导入。
            选完两个文件才允许提交；再次导入就是重新选两份文件再点一次。
          -->
          <div class="mt-3 flex flex-col gap-2">
            <div class="flex items-center gap-2">
              <span class="shrink-0 text-sm text-slate-500 dark:text-slate-400">
                {{ t('settings.sign.keyFile') }}
                <span class="mono text-slate-400 dark:text-slate-500">developer.key</span>
              </span>
              <el-button size="default" @click="keyInput?.click()">
                {{ t('settings.sign.choose') }}
              </el-button>
              <span
                class="min-w-0 flex-1 truncate text-sm text-slate-600 dark:text-slate-300"
                :title="keyFile?.name"
              >
                {{ keyFile?.name || t('settings.sign.notChosen') }}
              </span>
              <input
                ref="keyInput"
                type="file"
                accept=".key,.pem"
                class="hidden"
                @change="onPickKey"
              />
            </div>
            <div class="flex items-center gap-2">
              <span class="shrink-0 text-sm text-slate-500 dark:text-slate-400">
                {{ t('settings.sign.crtFile') }}
                <span class="mono text-slate-400 dark:text-slate-500">developer.crt</span>
              </span>
              <el-button size="default" @click="crtInput?.click()">
                {{ t('settings.sign.choose') }}
              </el-button>
              <span
                class="min-w-0 flex-1 truncate text-sm text-slate-600 dark:text-slate-300"
                :title="crtFile?.name"
              >
                {{ crtFile?.name || t('settings.sign.notChosen') }}
              </span>
              <input
                ref="crtInput"
                type="file"
                accept=".crt,.pem"
                class="hidden"
                @change="onPickCrt"
              />
            </div>
            <div class="flex flex-wrap items-center gap-2">
              <el-button
                type="primary"
                size="default"
                :loading="signing.importing"
                :disabled="!keyFile || !crtFile || signing.clearing"
                @click="doImport"
              >
                {{
                  signing.cert?.configured
                    ? t('settings.sign.reimport')
                    : t('settings.sign.import')
                }}
              </el-button>
              <el-button
                v-if="signing.cert?.configured"
                type="danger"
                text
                size="default"
                :loading="signing.clearing"
                :disabled="signing.importing"
                @click="doClear"
              >
                {{ t('settings.sign.clear') }}
              </el-button>
              <span
                v-if="signing.enabled && !signing.valid"
                class="text-sm text-amber-600 dark:text-amber-400"
              >
                {{ t('settings.sign.needCert') }}
              </span>
            </div>
          </div>
        </div>
      </section>

      <!--
        关于：仓库地址是写死的常量，不做成配置——它就是「这个程序是哪个」这个事实，
        没有第二个取值。两个仓库（主仓库 / Windows 版）都是常量。
      -->
      <section class="border-t border-slate-200 pt-3 dark:border-slate-700">
        <div class="flex items-center gap-2">
          <span class="text-lg font-medium text-slate-700 dark:text-slate-200">{{ t('settings.about.title') }}</span>
          <!-- 版本号：后端注入 window.__FPKSTUDIO__.version，浏览器开发时是 dev -->
          <span
            class="rounded-md bg-slate-100 px-2 py-0.5 text-xs font-medium tabular-nums text-slate-500 dark:bg-slate-800 dark:text-slate-400"
          >
            {{ versionLabel }}
          </span>
          <a
            :href="REPO_URL"
            target="_blank"
            rel="noopener noreferrer"
            class="text-slate-400 transition-colors hover:text-slate-700 dark:text-slate-500 dark:hover:text-slate-200"
            :title="t('settings.about.repo')"
            :aria-label="t('settings.about.repo')"
          >
            <!-- Element Plus 没有 GitHub 图标，这里直接内联官方 mark（16×16） -->
            <svg viewBox="0 0 16 16" width="16" height="16" fill="currentColor" aria-hidden="true">
              <path :d="GITHUB_MARK" />
            </svg>
          </a>
        </div>
        <p class="mt-1.5 text-sm leading-relaxed text-slate-500 dark:text-slate-400">
          {{ t('settings.about.desc') }}
        </p>
        <p class="mt-1.5 text-sm leading-relaxed text-slate-500 dark:text-slate-400">
          {{ t('settings.about.thanks') }}
        </p>
        <!--
          Windows 版：句首那个图标链到 fsfw 仓库（和上面这个仓库不是同一个），
          所以单独一个常量，别把 REPO_URL 改掉。
        -->
        <p class="mt-1.5 text-sm leading-relaxed text-slate-500 dark:text-slate-400">
          <a
            :href="WINDOWS_REPO_URL"
            target="_blank"
            rel="noopener noreferrer"
            class="mr-1 inline-flex align-[-2px] text-slate-400 transition-colors hover:text-slate-700 dark:text-slate-500 dark:hover:text-slate-200"
            :title="t('settings.about.windowsRepo')"
            :aria-label="t('settings.about.windowsRepo')"
          >
            <svg viewBox="0 0 16 16" width="16" height="16" fill="currentColor" aria-hidden="true">
              <path :d="GITHUB_MARK" />
            </svg>
          </a>
          {{ t('settings.about.windows') }}
        </p>
      </section>
    </div>
  </el-dialog>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Hide, View } from '@element-plus/icons-vue'
import DirSlot from './SettingsDirSlot.vue'
import { appVersion } from '@/runtime'
import {
  convertPaths,
  deleteAuthorizedFolder,
  getAuthorizedFolders,
  getAppSettings,
  saveAppSettings,
} from '@/api/endpoints'
import type { SettingsInfo } from '@/api/types'
import { isHostAvailable, openInFileManager, pickUserDirectory } from '@/trim/sdk'
import { trimErrorMessage } from '@/trim/errors'
import { indexSemantics } from '@/utils/semantic'
import { useThemeStore, type ThemeMode } from '@/stores/theme'
import { useLocaleStore } from '@/stores/locale'
import type { LocaleMode } from '@/i18n'
import { useLayoutStore, type LayoutMode } from '@/stores/layout'
import { useSigningStore } from '@/stores/signing'

type Slot = 'projectRoot' | 'outputDir'

/** 主题的循环顺序，文案走 i18n 的 settings.theme.<mode>。 */
const THEME_MODES: ThemeMode[] = ['light', 'dark', 'system']

/** 语言的三档；「跟随系统」是默认值，也是没存过偏好时的落点。 */
const LOCALE_MODES: { value: LocaleMode; labelKey: string }[] = [
  { value: 'zh-CN', labelKey: 'settings.locale.zh' },
  { value: 'en-US', labelKey: 'settings.locale.en' },
  { value: 'system', labelKey: 'settings.locale.system' },
]

/**
 * 界面形态的循环顺序（文案走 i18n 的 `settings.layout.<mode>`）。
 *
 * 「自动」放最后：和主题、语言那两档一致（具体值在前，跟随 / 自动那类兜底项在后）。
 */
const LAYOUT_MODES: LayoutMode[] = ['desktop', 'mobile', 'auto']

/** 开发模式（普通浏览器 / 未注入版本）显示 dev，打包后显示 v1.0.0。 */
const versionLabel = computed(() => (appVersion === 'dev' ? 'dev' : `v${appVersion}`))

/** 仓库地址：关于一节标题旁的图标链到这里。 */
const REPO_URL = 'https://github.com/shuangji66/fpkstudio'

/** Windows 版的仓库地址：关于一节最后一句句首的图标链到这里。 */
const WINDOWS_REPO_URL = 'https://github.com/shuangji66/fsfw'

/** GitHub 官方 mark 的路径（16×16 视口），两处图标共用一份。 */
const GITHUB_MARK =
  'M8 0C3.58 0 0 3.58 0 8c0 3.54 2.29 6.53 5.47 7.59.4.07.55-.17.55-.38 0-.19-.01-.82-.01-1.49-2.01.37-2.53-.49-2.69-.94-.09-.23-.48-.94-.82-1.13-.28-.15-.68-.52-.01-.53.63-.01 1.08.58 1.23.82.72 1.21 1.87.87 2.33.66.07-.52.28-.87.51-1.07-1.78-.2-3.64-.89-3.64-3.95 0-.87.31-1.59.82-2.15-.08-.2-.36-1.02.08-2.12 0 0 .67-.21 2.2.82a7.42 7.42 0 0 1 2-.27c.68 0 1.36.09 2 .27 1.53-1.04 2.2-.82 2.2-.82.44 1.1.16 1.92.08 2.12.51.56.82 1.27.82 2.15 0 3.07-1.87 3.75-3.65 3.95.29.25.54.73.54 1.48 0 1.07-.01 1.93-.01 2.2 0 .21.15.46.55.38A8.01 8.01 0 0 0 16 8c0-4.42-3.58-8-8-8Z'
type Translate = (key: string, named?: Record<string, unknown>) => string

const open = defineModel<boolean>({ required: true })

/** 目录设置真的变了才通知外面刷新项目列表（主题变了不用）。 */
const emit = defineEmits<{ saved: [] }>()

const { t, te, locale: i18nLocale } = useI18n()
const theme = useThemeStore()
const language = useLocaleStore()
const layout = useLayoutStore()
const signing = useSigningStore()

const info = ref<SettingsInfo | null>(null)
const semantics = ref<Record<string, string>>({})
/** 语义路径转换失败的原因；为空表示没出错（或压根没跑在飞牛里）。 */
const semanticsError = ref('')
const busy = ref(false)

/** 证书导入的两个文件；只存在这次弹窗会话里，导入成功就清空。 */
const keyInput = ref<HTMLInputElement | null>(null)
const crtInput = ref<HTMLInputElement | null>(null)
const keyFile = ref<File | null>(null)
const crtFile = ref<File | null>(null)
/** 指纹默认打码，点一下才显示。 */
const fingerprintVisible = ref(false)

const hostAvailable = computed(() => isHostAvailable())

const fail = (err: unknown): string => trimErrorMessage(t as Translate, te, err)

/** 目录能不能在文件管理器里打开：宿主能力 + 有路径（默认目录也算有）。 */
const canOpenFolder = (path: string | undefined): boolean => hostAvailable.value && Boolean(path)

async function openFolder(path: string | undefined) {
  if (!path) return
  try {
    await openInFileManager(path)
  } catch (e) {
    ElMessage.error(fail(e))
  }
}

/** 三档循环：找不到当前值时从头开始（本地偏好被手工改坏也不会卡住）。 */
function nextOf<T>(modes: readonly T[], current: T): T {
  const index = modes.indexOf(current)
  return modes[(index + 1) % modes.length]!
}

function cycleTheme() {
  theme.setMode(nextOf(THEME_MODES, theme.mode))
}

/** 语言按钮上写的是当前那一档的文案（「自动」也要能显示出来）。 */
const localeLabelKey = computed(
  () => LOCALE_MODES.find((item) => item.value === language.mode)?.labelKey ?? 'settings.locale.system',
)

function cycleLocale() {
  const index = LOCALE_MODES.findIndex((item) => item.value === language.mode)
  const next = LOCALE_MODES[(index + 1) % LOCALE_MODES.length]!
  language.setMode(next.value)
}

function cycleLayout() {
  layout.setMode(nextOf(LAYOUT_MODES, layout.mode))
}

const semanticOf = (slot: Slot): string => {
  const path = slot === 'projectRoot' ? info.value?.dirs.projectRoot : info.value?.dirs.outputDir
  return path ? semantics.value[path] ?? '' : ''
}

/** 证书状态标签：可用 = 绿，过期 / 不可用 = 黄，没导入 = 灰。 */
const certTagType = computed<'success' | 'warning' | 'info'>(() => {
  if (signing.cert?.valid) return 'success'
  if (signing.cert?.configured) return 'warning'
  return 'info'
})

const certTagText = computed(() => {
  const cert = signing.cert
  if (!cert) return t('settings.sign.cert.unknown')
  if (cert.valid) return t('settings.sign.cert.ready')
  if (cert.expired) return t('settings.sign.cert.expired')
  if (cert.configured) return t('settings.sign.cert.invalid')
  return t('settings.sign.cert.missing')
})

const subjectText = computed(() => {
  const cert = signing.cert
  if (!cert) return '—'
  return [cert.subjectCN, cert.subjectO].filter(Boolean).join(' / ') || '—'
})

const validityText = computed(() => {
  const cert = signing.cert
  if (!cert?.notBefore && !cert?.notAfter) return '—'
  return `${cert.notBefore || '—'} ~ ${cert.notAfter || '—'}`
})

const maskedFingerprint = computed(() => {
  const fp = signing.cert?.fingerprint ?? ''
  if (!fp) return '—'
  return fp.replace(/[0-9A-F]/gi, '•')
})

const fingerprintToggleTitle = computed(() =>
  t(
    fingerprintVisible.value
      ? 'settings.sign.hideFingerprint'
      : 'settings.sign.showFingerprint',
  ),
)

/** 「无证书时提示」是浏览器本地偏好，读写都过 store（它负责落 localStorage）。 */
const hintEnabled = computed({
  get: () => signing.hintEnabled,
  set: (on: boolean) => signing.setHintEnabled(on),
})

async function onToggleSign(value: string | number | boolean) {
  try {
    await signing.setEnabled(Boolean(value))
    // 开着但没证书时打包会被后端拦下，这里先把话说在前面。
    if (signing.enabled && !signing.valid) ElMessage.warning(t('settings.sign.needCert'))
  } catch (e) {
    ElMessage.error(fail(e))
  }
}

function onPickKey(event: Event) {
  const input = event.target as HTMLInputElement
  keyFile.value = input.files?.[0] ?? null
  // 清掉 value，才能把同一个文件再选一次（换证书时很常见）。
  input.value = ''
}

function onPickCrt(event: Event) {
  const input = event.target as HTMLInputElement
  crtFile.value = input.files?.[0] ?? null
  input.value = ''
}

async function doImport() {
  const key = keyFile.value
  const crt = crtFile.value
  if (!key || !crt) return
  try {
    await signing.importCert(key, crt)
    keyFile.value = null
    crtFile.value = null
    fingerprintVisible.value = false
    ElMessage.success(t('settings.sign.imported'))
  } catch (e) {
    ElMessage.error(fail(e))
  }
}

async function doClear() {
  try {
    await ElMessageBox.confirm(
      t('settings.sign.clearConfirm'),
      t('settings.sign.clearTitle'),
      {
        type: 'warning',
        confirmButtonText: t('common.confirm'),
        cancelButtonText: t('common.cancel'),
      },
    )
  } catch {
    return
  }
  try {
    await signing.clearCert()
    fingerprintVisible.value = false
    ElMessage.success(t('settings.sign.cleared'))
  } catch (e) {
    ElMessage.error(fail(e))
  }
}

async function onOpen() {
  fingerprintVisible.value = false
  await Promise.all([reload(), refreshSigning()])
}

async function refreshSigning() {
  try {
    await signing.load(true)
  } catch (e) {
    ElMessage.error(fail(e))
  }
}

/** 拉一次设置，并把两条路径的权限与语义路径一起问出来。 */
async function reload() {
  try {
    info.value = await getAppSettings()
  } catch (e) {
    ElMessage.error(fail(e))
    return
  }
  await refreshPathInfo()
}

/**
 * 把两条路径换成用户看得懂的展示路径（`trim.file.path`）。
 *
 * 转换失败时不再默默退回原始路径：设置没跑在飞牛里（接口本来就调不通）时安静处理，
 * 其他失败（scope 没声明、status 非 0…）在界面上给一句原因——不然用户看到的只是
 * 「语义路径没显示」，完全无从下手。
 */
async function refreshPathInfo() {
  semantics.value = {}
  semanticsError.value = ''

  const paths = [info.value?.dirs.projectRoot ?? '', info.value?.dirs.outputDir ?? ''].filter(
    Boolean,
  )
  if (!paths.length || !info.value?.trim.available) return

  try {
    semantics.value = indexSemantics(paths, await convertPaths(paths, i18nLocale.value))
  } catch (e) {
    semanticsError.value = fail(e)
  }
}

/**
 * 添加 / 更换某一栏的目录。
 *
 * 「换目录要先删掉旧目录的授权」——授权是加在系统里的，只改配置不删授权的话，
 * 一堆不再使用的目录会一直留在应用权限里。但删除必须发生在**拿到新目录之后**：
 * 先删再选的话，用户取消选择、或者选择器直接报错，旧目录的授权就没了，而配置
 * 里还写着它——应用会突然读不到自己的项目目录。
 *
 * 顺序：确认 → 拉起选择器 → 删旧授权（仅当真的换了目录）→ 落新配置。
 */
async function pick(slot: Slot) {
  if (!hostAvailable.value) {
    ElMessage.warning(t('trim.error.hostUnavailable'))
    return
  }
  if (info.value && !info.value.trim.available) {
    ElMessage.warning(info.value.trim.message)
    return
  }

  const current = slot === 'projectRoot' ? info.value?.dirs.projectRoot : info.value?.dirs.outputDir
  const fromUser =
    slot === 'projectRoot' ? info.value?.dirs.projectRootFromUser : info.value?.dirs.outputDirFromUser

  busy.value = true
  try {
    if (fromUser && current && !(await confirmReplace(current))) return

    // 目录授权只支持单选，但返回的是「当前用户授权给应用的目录」全集，所以拿选之前
    // 的那一份 diff 出新增的那个。列表现拉一次：弹窗打开之后用户可能已经删过授权，
    // 缓存里那份就不准了。
    //
    // 这份列表读不到时必须**中止**，不能拿一个空集合去 diff：那样 added 会等于 picked，
    // target 就落到 picked[0]——一个与本次操作毫无关系的旧授权目录上，接着 save 会把
    // 项目根切过去、还会把原目录的授权删掉。宁可让用户重按一次。
    let before: Set<string>
    try {
      before = new Set(await getAuthorizedFolders())
    } catch (e) {
      ElMessage.error(fail(e))
      return
    }
    const picked = await pickUserDirectory(
      t('settings.dirs.pickerTitle'),
      t('settings.dirs.pickerOk'),
    )
    // 空数组 = 用户没选就关掉了选择器（见 trim/sdk.ts 的说明），不是错误。
    if (!picked.length) {
      ElMessage.info(t('settings.dirs.canceled'))
      return
    }

    // 只有「恰好新增了一个授权目录」才能确定用户选的是哪个。diff 不出来（用户重选了
    // 一个已经授权过的目录）时不猜：猜错的代价是项目根整个换地方、旧目录的授权被删掉，
    // 而让用户重选一次只要几秒。
    const added = picked.filter((p) => !before.has(p))
    const target = added.length === 1 ? added[0]! : ''
    if (!target) {
      ElMessage.warning(t('settings.dirs.pickerAmbiguous'))
      return
    }
    if (target === current) {
      ElMessage.info(t('settings.dirs.unchanged'))
      return
    }

    // 顺序不能反：先把新目录落成配置（save 里会连后端一起切过去），确认切成功了
    // 再删旧授权。反过来的话，切换失败时旧授权已经没了，应用会读不到自己的目录。
    await save(slot, target)
    await dropAuthorization(current, fromUser)
  } catch (e) {
    ElMessage.error(fail(e))
  } finally {
    busy.value = false
  }
}

/**
 * 删掉一条不再使用的目录授权。
 *
 * 授权是加在系统里的，只改配置不删授权的话，一堆用不到的目录会一直留在应用权限里，
 * 所以换目录 / 取消设置都要顺手删掉。但这一步永远是**最后**做的：它失败了最多是
 * 留一条多余的授权，而放在切换之前就会变成「配置指着一个没有权限的目录」。
 */
async function dropAuthorization(path: string | undefined, fromUser: boolean | undefined) {
  if (!fromUser || !path || !hostAvailable.value || !info.value?.trim.available) return
  try {
    await deleteAuthorizedFolder(path)
  } catch (e) {
    ElMessage.warning(fail(e))
  }
}

/** 取消设置（并删掉授权），回到环境变量给的默认目录。 */
async function clear(slot: Slot) {
  const current = slot === 'projectRoot' ? info.value?.dirs.projectRoot : info.value?.dirs.outputDir
  const fromUser =
    slot === 'projectRoot' ? info.value?.dirs.projectRootFromUser : info.value?.dirs.outputDirFromUser

  try {
    if (fromUser && current && hostAvailable.value && info.value?.trim.available) {
      await confirmClear(current)
    }
    await save(slot, '')
    await dropAuthorization(current, fromUser)
  } catch (e) {
    if (e === 'cancel' || e === 'close') return
    ElMessage.error(fail(e))
  }
}

async function save(slot: Slot, path: string) {
  const patch = slot === 'projectRoot' ? { projectRoot: path } : { outputDir: path }
  info.value = await saveAppSettings(patch)
  await refreshPathInfo()
  emit('saved')
  ElMessage.success(t('settings.dirs.saved'))
}

async function confirmReplace(path: string): Promise<boolean> {
  try {
    await ElMessageBox.confirm(
      t('settings.dirs.replaceConfirm', { path }),
      t('settings.dirs.replaceTitle'),
      { type: 'warning', confirmButtonText: t('common.confirm'), cancelButtonText: t('common.cancel') },
    )
    return true
  } catch {
    return false
  }
}

async function confirmClear(path: string): Promise<void> {
  await ElMessageBox.confirm(
    t('settings.dirs.clearConfirm', { path }),
    t('settings.dirs.clearTitle'),
    { type: 'warning', confirmButtonText: t('common.confirm'), cancelButtonText: t('common.cancel') },
  )
}
</script>
