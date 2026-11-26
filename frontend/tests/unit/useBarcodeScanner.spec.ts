import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { defineComponent, h } from 'vue'
import { mount } from '@vue/test-utils'
import { useBarcodeScanner } from '~/composables/useBarcodeScanner'

describe('useBarcodeScanner Composable', () => {
  let wrapper: any = null

  beforeEach(() => {
    vi.clearAllMocks()
  })

  afterEach(() => {
    if (wrapper) {
      wrapper.unmount()
      wrapper = null
    }
  })

  it('dispatches barcode upon receiving rapid keystrokes followed by Enter', () => {
    const onScan = vi.fn()

    const TestComponent = defineComponent({
      setup() {
        useBarcodeScanner(onScan, { burstThresholdMs: 40, minBarcodeLength: 4, soundFeedback: false })
        return () => h('div', 'scanner test')
      },
    })

    wrapper = mount(TestComponent)

    // Simulate hardware barcode scanner sending '890123' in rapid succession
    const barcodeKeys = ['8', '9', '0', '1', '2', '3']
    for (const char of barcodeKeys) {
      window.dispatchEvent(new KeyboardEvent('keydown', { key: char }))
    }

    // Terminating Enter key
    const enterEvent = new KeyboardEvent('keydown', { key: 'Enter', cancelable: true })
    window.dispatchEvent(enterEvent)

    expect(onScan).toHaveBeenCalledTimes(1)
    expect(onScan).toHaveBeenCalledWith('890123')
  })

  it('discards buffer if keystroke delay exceeds hardware burst threshold', () => {
    const onScan = vi.fn()

    const TestComponent = defineComponent({
      setup() {
        useBarcodeScanner(onScan, { burstThresholdMs: 40, minBarcodeLength: 4, soundFeedback: false })
        return () => h('div', 'scanner test')
      },
    })

    wrapper = mount(TestComponent)

    // First key at time 1000
    vi.spyOn(Date, 'now').mockReturnValue(1000)
    window.dispatchEvent(new KeyboardEvent('keydown', { key: '8' }))

    // Second key arrives 100ms later (>40ms burst threshold) -> resets buffer
    vi.spyOn(Date, 'now').mockReturnValue(1100)
    window.dispatchEvent(new KeyboardEvent('keydown', { key: '9' }))

    // Enter key arrives
    vi.spyOn(Date, 'now').mockReturnValue(1110)
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', cancelable: true }))

    // Buffer only had '9' which is < minBarcodeLength of 4 -> discarded
    expect(onScan).not.toHaveBeenCalled()
  })

  it('ignores modifier keys like Shift, Control, Alt', () => {
    const onScan = vi.fn()

    const TestComponent = defineComponent({
      setup() {
        useBarcodeScanner(onScan, { burstThresholdMs: 40, minBarcodeLength: 4, soundFeedback: false })
        return () => h('div', 'scanner test')
      },
    })

    wrapper = mount(TestComponent)

    vi.spyOn(Date, 'now').mockReturnValue(1000)
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Shift' }))
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Control' }))
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Alt' }))
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'A' }))
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'B' }))
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'C' }))
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'D' }))
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', cancelable: true }))

    expect(onScan).toHaveBeenCalledWith('ABCD')
  })
})
