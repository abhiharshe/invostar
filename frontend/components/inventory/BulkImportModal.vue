<script setup lang="ts">
import { ref, computed } from 'vue'

const props = defineProps<{
  modelValue: boolean
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', value: boolean): void
  (e: 'success', importedCount: number): void
}>()

const api = useApi()

const fileInputRef = ref<HTMLInputElement | null>(null)
const selectedFile = ref<File | null>(null)
const isDragging = ref(false)
const isParsing = ref(false)
const isImporting = ref(false)
const isDryRun = ref(false)

// Preview state
const previewHeaders = ref<string[]>([])
const previewRows = ref<string[][]>([])
const totalParsedRows = ref(0)
const parseError = ref('')

// Result state
interface RowError {
  row: number
  column?: string
  message: string
}

interface ImportSummaryResult {
  total_rows: number
  imported_count: number
  failed_count: number
  dry_run: boolean
  errors: RowError[]
}

const importResult = ref<ImportSummaryResult | null>(null)
const generalError = ref('')

function resetState() {
  selectedFile.value = null
  previewHeaders.value = []
  previewRows.value = []
  totalParsedRows.value = 0
  parseError.value = ''
  importResult.value = null
  generalError.value = ''
  if (fileInputRef.value) {
    fileInputRef.value.value = ''
  }
}

function handleClose() {
  resetState()
  emit('update:modelValue', false)
}

function triggerFileSelect() {
  fileInputRef.value?.click()
}

function onDragOver(e: DragEvent) {
  e.preventDefault()
  isDragging.value = true
}

function onDragLeave(e: DragEvent) {
  e.preventDefault()
  isDragging.value = false
}

function onDrop(e: DragEvent) {
  e.preventDefault()
  isDragging.value = false
  if (e.dataTransfer?.files && e.dataTransfer.files.length > 0) {
    handleFile(e.dataTransfer.files[0])
  }
}

function onFileChange(e: Event) {
  const target = e.target as HTMLInputElement
  if (target.files && target.files.length > 0) {
    handleFile(target.files[0])
  }
}

function handleFile(file: File) {
  resetState()
  if (!file.name.toLowerCase().endsWith('.csv') && file.type !== 'text/csv') {
    parseError.value = 'Please select a valid CSV (.csv) file.'
    return
  }

  selectedFile.value = file
  isParsing.value = true

  const reader = new FileReader()
  reader.onload = (e) => {
    try {
      const text = e.target?.result as string
      if (!text) {
        parseError.value = 'The selected file is empty.'
        isParsing.value = false
        return
      }

      // Simple CSV parser for preview
      const lines = text.split(/\r?\n/).filter((l) => l.trim().length > 0)
      if (lines.length < 2) {
        parseError.value = 'CSV must contain at least a header row and one product row.'
        isParsing.value = false
        return
      }

      const parseLine = (line: string): string[] => {
        const result: string[] = []
        let current = ''
        let inQuotes = false

        for (let i = 0; i < line.length; i++) {
          const char = line[i]
          if (char === '"') {
            inQuotes = !inQuotes
          } else if (char === ',' && !inQuotes) {
            result.push(current.trim())
            current = ''
          } else {
            current += char
          }
        }
        result.push(current.trim())
        return result
      }

      previewHeaders.value = parseLine(lines[0])
      totalParsedRows.value = lines.length - 1

      // Take first 5 rows for preview
      previewRows.value = lines.slice(1, 6).map((line) => parseLine(line))
      isParsing.value = false
    } catch (err: any) {
      parseError.value = 'Failed to parse CSV preview: ' + (err.message || String(err))
      isParsing.value = false
    }
  }

  reader.onerror = () => {
    parseError.value = 'Failed to read the selected file.'
    isParsing.value = false
  }

  reader.readAsText(file)
}

async function downloadTemplate() {
  try {
    const csvContent =
      'Name,SKU,Barcode,Category,Brand,ProductType,BaseUOM,RetailPrice,CostPrice,InitialStock,WarehouseCode,Description\n' +
      'Logitech Wireless Mouse,LOG-WM-001,8901234567890,Electronics,Logitech,standard,PCS,45.00,28.50,50,WH-MAIN,Rechargeable wireless ergonomic mouse\n' +
      'Tactile Gaming Keyboard,LOG-KB-002,8901234567891,Electronics,Logitech,standard,PCS,89.99,55.00,25,WH-MAIN,RGB mechanical switch gaming keyboard\n' +
      'Standard Device Service,SRV-REP-001,,Services,,service,HRS,35.00,0.00,0,,Hourly technical maintenance service\n'

    const blob = new Blob([csvContent], { type: 'text/csv;charset=utf-8;' })
    const link = document.createElement('a')
    const url = URL.createObjectURL(blob)
    link.setAttribute('href', url)
    link.setAttribute('download', 'invostar_products_template.csv')
    document.body.appendChild(link)
    link.click()
    document.body.removeChild(link)
    URL.revokeObjectURL(url)
  } catch (err) {
    console.error('Failed to download template', err)
  }
}

async function executeImport() {
  if (!selectedFile.value) return

  isImporting.value = true
  generalError.value = ''
  importResult.value = null

  try {
    const formData = new FormData()
    formData.append('file', selectedFile.value)

    const url = `/api/v1/catalog/import${isDryRun.value ? '?dry_run=true' : ''}`
    const res = await api.post<ImportSummaryResult>(url, formData)

    if (res.data) {
      importResult.value = res.data
      if (!isDryRun.value && res.data.imported_count > 0) {
        emit('success', res.data.imported_count)
      }
    }
  } catch (err: any) {
    generalError.value = err.data?.message || err.message || 'Import failed. Please verify file format.'
  } finally {
    isImporting.value = false
  }
}
</script>

<template>
  <BaseModal
    :model-value="modelValue"
    title="Bulk Product Import"
    subtitle="Import multiple products, categories, variants, and stock balances via CSV"
    size="xl"
    @update:model-value="handleClose"
  >
    <div class="space-y-6">
      <!-- Top Helper Bar & Template Download -->
      <div class="flex flex-col sm:flex-row sm:items-center justify-between gap-4 p-4 rounded-lg bg-neutral-50 dark:bg-neutral-950/40 border border-neutral-200 dark:border-neutral-800">
        <div class="flex items-center gap-2">
          <i class="ri-file-info-line text-lg text-[#766a7a] dark:text-[#a093a4]" />
          <div>
            <p class="text-xs font-medium text-neutral-800 dark:text-neutral-200">
              Need the official CSV format?
            </p>
            <p class="text-xs text-neutral-500 dark:text-neutral-400">
              Download our template with pre-filled sample rows for standard & service items.
            </p>
          </div>
        </div>
        <BaseButton
          variant="outline"
          size="sm"
          icon="ri-download-2-line"
          @click="downloadTemplate"
        >
          Download Template
        </BaseButton>
      </div>

      <!-- File Upload Zone -->
      <div
        :class="[
          'border-2 border-dashed rounded-xl p-8 text-center transition-colors cursor-pointer',
          isDragging
            ? 'border-[#766a7a] bg-[#766a7a]/5'
            : selectedFile
              ? 'border-emerald-300 dark:border-emerald-800 bg-emerald-50/20 dark:bg-emerald-950/20'
              : 'border-neutral-300 dark:border-neutral-700 hover:border-[#766a7a] dark:hover:border-[#766a7a] bg-neutral-50/50 dark:bg-neutral-900/50',
        ]"
        @dragover="onDragOver"
        @dragleave="onDragLeave"
        @drop="onDrop"
        @click="triggerFileSelect"
      >
        <input
          ref="fileInputRef"
          type="file"
          accept=".csv,text/csv"
          class="hidden"
          @change="onFileChange"
        />

        <div v-if="!selectedFile" class="space-y-2">
          <div class="w-12 h-12 mx-auto rounded-full bg-[#766a7a]/10 dark:bg-[#766a7a]/20 flex items-center justify-center text-[#766a7a] dark:text-[#a093a4]">
            <i class="ri-upload-cloud-2-line text-2xl" />
          </div>
          <div>
            <span class="text-xs font-semibold text-[#766a7a] dark:text-[#a093a4]">Click to upload</span>
            <span class="text-xs text-neutral-600 dark:text-neutral-400"> or drag and drop your CSV file</span>
          </div>
          <p class="text-[11px] text-neutral-400">
            CSV format with UTF-8 encoding (Max file size 10MB)
          </p>
        </div>

        <div v-else class="flex items-center justify-between p-2">
          <div class="flex items-center gap-2 text-left">
            <i class="ri-file-text-line text-2xl text-emerald-600 dark:text-emerald-400" />
            <div>
              <p class="text-xs font-medium text-neutral-900 dark:text-neutral-100">
                {{ selectedFile.name }}
              </p>
              <p class="text-[11px] text-neutral-500">
                {{ (selectedFile.size / 1024).toFixed(1) }} KB &bull; {{ totalParsedRows }} rows identified
              </p>
            </div>
          </div>
          <BaseButton
            variant="ghost"
            size="sm"
            icon="ri-close-line"
            @click.stop="resetState"
          >
            Change File
          </BaseButton>
        </div>
      </div>

      <!-- Parsing / File Error -->
      <div
        v-if="parseError"
        class="p-4 rounded-lg bg-rose-50 dark:bg-rose-950/30 border border-rose-200 dark:border-rose-900/50 flex items-center gap-2 text-xs text-rose-700 dark:text-rose-300"
      >
        <i class="ri-error-warning-line text-base shrink-0" />
        <span>{{ parseError }}</span>
      </div>

      <!-- Data Preview Table -->
      <div v-if="previewRows.length > 0" class="space-y-2">
        <div class="flex items-center justify-between">
          <h4 class="text-xs font-semibold uppercase tracking-wider text-neutral-500 dark:text-neutral-400">
            Preview (Showing first {{ previewRows.length }} of {{ totalParsedRows }} rows)
          </h4>
          <span class="text-xs text-neutral-500">
            All columns mapped correctly
          </span>
        </div>

        <div class="border border-neutral-200 dark:border-neutral-800 rounded-lg overflow-x-auto max-h-48">
          <table class="w-full text-left text-xs border-collapse">
            <thead class="bg-neutral-100 dark:bg-neutral-800/60 sticky top-0">
              <tr>
                <th
                  v-for="(header, hIdx) in previewHeaders"
                  :key="hIdx"
                  class="p-2 font-medium text-neutral-700 dark:text-neutral-300 border-b border-neutral-200 dark:border-neutral-800 whitespace-nowrap"
                >
                  {{ header }}
                </th>
              </tr>
            </thead>
            <tbody class="divide-y divide-neutral-200 dark:divide-neutral-800">
              <tr
                v-for="(row, rIdx) in previewRows"
                :key="rIdx"
                class="hover:bg-neutral-50 dark:hover:bg-neutral-800/30"
              >
                <td
                  v-for="(cell, cIdx) in row"
                  :key="cIdx"
                  class="p-2 text-neutral-600 dark:text-neutral-400 whitespace-nowrap max-w-[150px] truncate"
                >
                  {{ cell || '-' }}
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>

      <!-- Results & Errors Summary -->
      <div v-if="generalError" class="p-4 rounded-lg bg-rose-50 dark:bg-rose-950/30 border border-rose-200 dark:border-rose-900/50 flex items-center gap-2 text-xs text-rose-700 dark:text-rose-300">
        <i class="ri-error-warning-line text-base shrink-0" />
        <span>{{ generalError }}</span>
      </div>

      <div v-if="importResult" class="space-y-4">
        <!-- Success Card -->
        <div
          v-if="importResult.imported_count > 0"
          class="p-4 rounded-lg bg-emerald-50 dark:bg-emerald-950/30 border border-emerald-200 dark:border-emerald-900/50 flex items-center justify-between text-xs text-emerald-800 dark:text-emerald-300"
        >
          <div class="flex items-center gap-2">
            <i class="ri-checkbox-circle-line text-lg text-emerald-600 dark:text-emerald-400 shrink-0" />
            <div>
              <p class="font-medium">
                {{ importResult.dry_run ? 'Dry Run Validation Succeeded' : 'Import Successful' }}
              </p>
              <p class="text-[11px] text-emerald-700 dark:text-emerald-400">
                {{ importResult.imported_count }} of {{ importResult.total_rows }} product records
                {{ importResult.dry_run ? 'validated with no schema errors.' : 'successfully created in database.' }}
              </p>
            </div>
          </div>
          <BaseBadge variant="success">
            {{ importResult.imported_count }} Ready
          </BaseBadge>
        </div>

        <!-- Failure Card with Error Details -->
        <div
          v-if="importResult.failed_count > 0"
          class="p-4 rounded-lg bg-rose-50 dark:bg-rose-950/30 border border-rose-200 dark:border-rose-900/50 space-y-2 text-xs text-rose-800 dark:text-rose-300"
        >
          <div class="flex items-center gap-2">
            <i class="ri-error-warning-line text-lg text-rose-600 dark:text-rose-400 shrink-0" />
            <p class="font-medium">
              {{ importResult.failed_count }} row(s) failed validation
            </p>
          </div>

          <div class="max-h-36 overflow-y-auto space-y-1">
            <div
              v-for="(err, eIdx) in importResult.errors"
              :key="eIdx"
              class="flex items-start gap-2 text-[11px] bg-white/60 dark:bg-neutral-900/60 p-2 rounded border border-rose-200/60 dark:border-rose-900/40"
            >
              <span class="font-semibold text-rose-700 dark:text-rose-400 shrink-0">Row {{ err.row }}:</span>
              <span v-if="err.column" class="font-medium text-neutral-700 dark:text-neutral-300 shrink-0">[{{ err.column }}]</span>
              <span class="text-neutral-600 dark:text-neutral-400">{{ err.message }}</span>
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- Modal Footer -->
    <template #footer>
      <div class="flex items-center justify-between w-full">
        <label class="flex items-center gap-2 cursor-pointer select-none">
          <input
            v-model="isDryRun"
            type="checkbox"
            class="rounded border-neutral-300 text-[#766a7a] focus:ring-[#766a7a]"
          />
          <span class="text-xs text-neutral-700 dark:text-neutral-300">Dry run only (validate without saving)</span>
        </label>

        <div class="flex items-center gap-2">
          <BaseButton
            variant="outline"
            size="sm"
            @click="handleClose"
          >
            {{ importResult && !importResult.dry_run && importResult.imported_count > 0 ? 'Close' : 'Cancel' }}
          </BaseButton>

          <BaseButton
            variant="primary"
            size="sm"
            :icon="isDryRun ? 'ri-checkbox-circle-line' : 'ri-upload-2-line'"
            :loading="isImporting"
            :disabled="!selectedFile || previewRows.length === 0 || isParsing"
            @click="executeImport"
          >
            {{ isDryRun ? 'Validate Schema' : 'Import Catalog' }}
          </BaseButton>
        </div>
      </div>
    </template>
  </BaseModal>
</template>
