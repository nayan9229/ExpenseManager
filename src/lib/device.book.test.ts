/**
 * The Bootstrapped marker per Book (ADR-0005): each Book has its own Ledger
 * and Receipt Store to set up, so the device remembers Bootstrap per Book.
 * The marker a device held before Books is the Family Book's.
 */
import { IDBKeyRange, indexedDB } from 'fake-indexeddb'
import { afterEach, describe, expect, test } from 'vitest'
import { FAMILY_BOOK, setCurrentBook } from './book'
import { ExpenseDb } from './db'
import { deviceSettingsSaved, forgetBootstrapped, isBootstrapped, loadDeviceSettings, markBootstrapped, type DeviceStore } from './device'

const HOME_BUILD = '1HomeBuildFolder_x-9'

function memoryStore(): DeviceStore & { map: Map<string, string> } {
  const map = new Map<string, string>()
  return {
    map,
    getItem: (key) => map.get(key) ?? null,
    setItem: (key, value) => void map.set(key, value),
    removeItem: (key) => void map.delete(key),
  }
}

afterEach(() => setCurrentBook(FAMILY_BOOK))

describe('the Bootstrapped marker of each Book', () => {
  test('a device that Bootstrapped before Books is Bootstrapped for Family, and for no other Book', () => {
    const store = memoryStore()
    store.setItem('fem.bootstrapped', '1')

    expect(isBootstrapped(store, FAMILY_BOOK)).toBe(true)
    expect(isBootstrapped(store, HOME_BUILD)).toBe(false)
  })

  test('marking and forgetting one Book leaves every other Book as it was', () => {
    const store = memoryStore()

    markBootstrapped(store, HOME_BUILD)
    expect([isBootstrapped(store, HOME_BUILD), isBootstrapped(store, FAMILY_BOOK), isBootstrapped(store, 'another-book')]).toEqual([true, false, false])

    markBootstrapped(store, FAMILY_BOOK)
    forgetBootstrapped(store, HOME_BUILD)
    expect([isBootstrapped(store, HOME_BUILD), isBootstrapped(store, FAMILY_BOOK)]).toEqual([false, true])

    forgetBootstrapped(store, FAMILY_BOOK)
    expect(isBootstrapped(store, FAMILY_BOOK)).toBe(false)
  })

  test('Family’s marker is kept where it always was, so an older build of the app still finds it', () => {
    const store = memoryStore()

    markBootstrapped(store, FAMILY_BOOK)

    expect([...store.map]).toEqual([['fem.bootstrapped', '1']])
  })

  test('with no Book named it is the current Book’s marker', () => {
    const store = memoryStore()

    markBootstrapped(store)
    setCurrentBook(HOME_BUILD)
    expect(isBootstrapped(store)).toBe(false)
    markBootstrapped(store)
    expect(isBootstrapped(store)).toBe(true)
    forgetBootstrapped(store)

    expect([isBootstrapped(store, HOME_BUILD), isBootstrapped(store, FAMILY_BOOK)]).toEqual([false, true])
  })

  test('each Book’s marker survives a reload', async () => {
    const name = `device-book-${Date.now()}`
    const open = () => new ExpenseDb(name, { indexedDB, IDBKeyRange }, `${name}-legacy`)
    await loadDeviceSettings(open(), memoryStore())

    markBootstrapped(undefined, FAMILY_BOOK)
    markBootstrapped(undefined, HOME_BUILD)
    await deviceSettingsSaved()
    await loadDeviceSettings(open(), memoryStore())

    expect([isBootstrapped(undefined, FAMILY_BOOK), isBootstrapped(undefined, HOME_BUILD), isBootstrapped(undefined, 'another-book')]).toEqual([true, true, false])
  })
})
