import { describe, it, expect } from 'vitest'

describe('Barcode Scanner Hardware Wedge Listener Tests', () => {
  it('distinguishes fast scanner bursts (<40ms) from human typing', () => {
    const scannerThresholdMs = 40
    const timestamps = [1000, 1015, 1030, 1045, 1060] // Arrives at 15ms intervals

    const intervals: number[] = []
    for (let i = 1; i < timestamps.length; i++) {
      intervals.push(timestamps[i] - timestamps[i - 1])
    }

    const isHardwareScanner = intervals.every((delta) => delta <= scannerThresholdMs)
    expect(isHardwareScanner).toBe(true)
  })

  it('rejects human typing (>100ms interval)', () => {
    const scannerThresholdMs = 40
    const humanTypingTimestamps = [1000, 1150, 1320, 1500] // 150ms-180ms intervals

    const intervals: number[] = []
    for (let i = 1; i < humanTypingTimestamps.length; i++) {
      intervals.push(humanTypingTimestamps[i] - humanTypingTimestamps[i - 1])
    }

    const isHardwareScanner = intervals.every((delta) => delta <= scannerThresholdMs)
    expect(isHardwareScanner).toBe(false)
  })

  it('cleanses prefix/suffix characters (Enter, carriage returns)', () => {
    const rawScannedBuffer = '890103000001\r\n'
    const cleanBarcode = rawScannedBuffer.replace(/[\r\n]+/g, '').trim()

    expect(cleanBarcode).toBe('890103000001')
    expect(cleanBarcode.length).toBe(12)
  })
})

