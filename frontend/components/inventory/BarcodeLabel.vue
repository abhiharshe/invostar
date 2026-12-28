<template>
  <!-- Sized in millimetres: this is the printed label itself. The border sits half a millimetre
       inside the edge, so a printer's feed tolerance does not cut it off. -->
  <div class="bg-white text-neutral-900" style="width: 50mm; height: 24.8mm; padding: 0.5mm">
    <div class="flex h-full flex-col items-center justify-between overflow-hidden text-center leading-none" style="border: 0.25mm solid #000; padding: 0.5mm 1mm">
      <p class="w-full truncate font-semibold" style="font-size: 7pt">{{ item.name }}</p>
      <p class="w-full truncate" style="font-size: 6pt">{{ item.variant ? `${item.variant} · ` : '' }}{{ item.sku }}</p>
      <svg v-show="encodable" ref="bars" class="w-full" style="height: 9mm" />
      <p v-if="!encodable" role="alert" style="font-size: 6pt">Cannot be encoded as a barcode</p>
      <p class="font-mono" style="font-size: 6pt">{{ code }}</p>
      <p class="font-semibold" style="font-size: 7pt">{{ money(item.price) }} / {{ item.uom }}</p>
    </div>
  </div>
</template>

<script setup lang="ts">
import JsBarcode from 'jsbarcode'
import { computed, onMounted, ref, watch } from 'vue'
import { useBrandingStore } from '~/stores/branding'
import { barcodeFormat, labelCode, type LabelItem } from '~/utils/labels'

const props = defineProps<{ item: LabelItem }>()
const money = useBrandingStore().formatMoney

const bars = ref<SVGSVGElement | null>(null)
const encodable = ref(true)
const code = computed(() => labelCode(props.item))

function draw() {
  if (!bars.value) return
  encodable.value = false
  if (!code.value) return
  JsBarcode(bars.value, code.value, {
    format: barcodeFormat(code.value),
    displayValue: false,
    margin: 0,
    // The blank quiet zone a scanner needs on each side, in bar widths.
    marginLeft: 20,
    marginRight: 20,
    width: 2,
    height: 40,
    valid: (ok: boolean) => (encodable.value = ok),
  })
  // Stretching sideways keeps the bar ratios, and fills the label whatever the code length.
  bars.value.setAttribute('preserveAspectRatio', 'none')
}

onMounted(draw)
watch(code, draw)
</script>
