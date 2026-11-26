import type { OfflineOrder, ParkedCart } from '../stores/posCart'

const DB_NAME = 'invostar_pos_db'
const DB_VERSION = 1
const ORDERS_STORE = 'offline_orders'
const PARKED_STORE = 'parked_carts'

let memoryOrdersFallback: OfflineOrder[] = []
let memoryParkedFallback: ParkedCart[] = []

export function isIndexedDBAvailable(): boolean {
  return typeof window !== 'undefined' && typeof window.indexedDB !== 'undefined'
}

export function openPOSDatabase(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    if (!isIndexedDBAvailable()) {
      return reject(new Error('IndexedDB is not available in this environment'))
    }

    const request = window.indexedDB.open(DB_NAME, DB_VERSION)

    request.onupgradeneeded = (event) => {
      const db = (event.target as IDBOpenDBRequest).result
      if (!db.objectStoreNames.contains(ORDERS_STORE)) {
        db.createObjectStore(ORDERS_STORE, { keyPath: 'syncId' })
      }
      if (!db.objectStoreNames.contains(PARKED_STORE)) {
        db.createObjectStore(PARKED_STORE, { keyPath: 'id' })
      }
    }

    request.onsuccess = () => {
      resolve(request.result)
    }

    request.onerror = () => {
      reject(request.error)
    }
  })
}

// --- Offline Orders Storage ---

export async function getStoredOfflineOrders(): Promise<OfflineOrder[]> {
  if (!isIndexedDBAvailable()) {
    return [...memoryOrdersFallback]
  }

  try {
    const db = await openPOSDatabase()
    return new Promise((resolve, reject) => {
      const tx = db.transaction(ORDERS_STORE, 'readonly')
      const store = tx.objectStore(ORDERS_STORE)
      const req = store.getAll()
      req.onsuccess = () => resolve(req.result as OfflineOrder[])
      req.onerror = () => reject(req.error)
    })
  } catch (err) {
    console.warn('Failed to load offline orders from IndexedDB:', err)
    return [...memoryOrdersFallback]
  }
}

export async function saveStoredOfflineOrder(order: OfflineOrder): Promise<void> {
  if (!isIndexedDBAvailable()) {
    const idx = memoryOrdersFallback.findIndex(o => o.syncId === order.syncId)
    if (idx >= 0) {
      memoryOrdersFallback[idx] = order
    } else {
      memoryOrdersFallback.push(order)
    }
    return
  }

  try {
    const db = await openPOSDatabase()
    return new Promise((resolve, reject) => {
      const tx = db.transaction(ORDERS_STORE, 'readwrite')
      const store = tx.objectStore(ORDERS_STORE)
      const req = store.put(order)
      req.onsuccess = () => resolve()
      req.onerror = () => reject(req.error)
    })
  } catch (err) {
    console.warn('Failed to save offline order to IndexedDB:', err)
    memoryOrdersFallback.push(order)
  }
}

export async function removeStoredOfflineOrder(syncId: string): Promise<void> {
  if (!isIndexedDBAvailable()) {
    memoryOrdersFallback = memoryOrdersFallback.filter(o => o.syncId !== syncId)
    return
  }

  try {
    const db = await openPOSDatabase()
    return new Promise((resolve, reject) => {
      const tx = db.transaction(ORDERS_STORE, 'readwrite')
      const store = tx.objectStore(ORDERS_STORE)
      const req = store.delete(syncId)
      req.onsuccess = () => resolve()
      req.onerror = () => reject(req.error)
    })
  } catch (err) {
    console.warn('Failed to remove offline order from IndexedDB:', err)
    memoryOrdersFallback = memoryOrdersFallback.filter(o => o.syncId !== syncId)
  }
}

export async function clearStoredOfflineOrders(): Promise<void> {
  memoryOrdersFallback = []
  if (!isIndexedDBAvailable()) {
    return
  }

  try {
    const db = await openPOSDatabase()
    return new Promise((resolve, reject) => {
      const tx = db.transaction(ORDERS_STORE, 'readwrite')
      const store = tx.objectStore(ORDERS_STORE)
      const req = store.clear()
      req.onsuccess = () => resolve()
      req.onerror = () => reject(req.error)
    })
  } catch (err) {
    console.warn('Failed to clear offline orders from IndexedDB:', err)
  }
}

// --- Parked Carts Storage ---

export async function getStoredParkedCarts(): Promise<ParkedCart[]> {
  if (!isIndexedDBAvailable()) {
    return [...memoryParkedFallback]
  }

  try {
    const db = await openPOSDatabase()
    return new Promise((resolve, reject) => {
      const tx = db.transaction(PARKED_STORE, 'readonly')
      const store = tx.objectStore(PARKED_STORE)
      const req = store.getAll()
      req.onsuccess = () => resolve(req.result as ParkedCart[])
      req.onerror = () => reject(req.error)
    })
  } catch (err) {
    console.warn('Failed to load parked carts from IndexedDB:', err)
    return [...memoryParkedFallback]
  }
}

export async function saveStoredParkedCart(parked: ParkedCart): Promise<void> {
  if (!isIndexedDBAvailable()) {
    const idx = memoryParkedFallback.findIndex(p => p.id === parked.id)
    if (idx >= 0) {
      memoryParkedFallback[idx] = parked
    } else {
      memoryParkedFallback.push(parked)
    }
    return
  }

  try {
    const db = await openPOSDatabase()
    return new Promise((resolve, reject) => {
      const tx = db.transaction(PARKED_STORE, 'readwrite')
      const store = tx.objectStore(PARKED_STORE)
      const req = store.put(parked)
      req.onsuccess = () => resolve()
      req.onerror = () => reject(req.error)
    })
  } catch (err) {
    console.warn('Failed to save parked cart to IndexedDB:', err)
    memoryParkedFallback.push(parked)
  }
}

export async function removeStoredParkedCart(id: string): Promise<void> {
  if (!isIndexedDBAvailable()) {
    memoryParkedFallback = memoryParkedFallback.filter(p => p.id !== id)
    return
  }

  try {
    const db = await openPOSDatabase()
    return new Promise((resolve, reject) => {
      const tx = db.transaction(PARKED_STORE, 'readwrite')
      const store = tx.objectStore(PARKED_STORE)
      const req = store.delete(id)
      req.onsuccess = () => resolve()
      req.onerror = () => reject(req.error)
    })
  } catch (err) {
    console.warn('Failed to remove parked cart from IndexedDB:', err)
    memoryParkedFallback = memoryParkedFallback.filter(p => p.id !== id)
  }
}

export function resetStorageForTesting() {
  memoryOrdersFallback = []
  memoryParkedFallback = []
}
