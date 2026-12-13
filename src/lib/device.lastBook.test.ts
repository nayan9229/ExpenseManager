/**
 * The last Book each Member used on this phone (spec: "On the device"), so
 * the app reopens where they were rather than in Family every time.
 */
import { IDBKeyRange, indexedDB } from 'fake-indexeddb'
import { describe, expect, test } from 'vitest'
import { FAMILY_BOOK } from './book'
import { ExpenseDb } from './db'
import { deviceSettingsSaved, lastBookOf, loadDeviceSettings, rememberLastBook, type DeviceStore } from './device'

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

describe('the last Book of each Member', () => {
  test('a Member with no history on this phone has none', () => {
    expect(lastBookOf('papa', memoryStore())).toBeNull()
  })

  test('is kept per Member', () => {
    const store = memoryStore()

    rememberLastBook('papa', HOME_BUILD, store)
    rememberLastBook('mummy', FAMILY_BOOK, store)

    expect([lastBookOf('papa', store), lastBookOf('mummy', store), lastBookOf('riya', store)]).toEqual([HOME_BUILD, FAMILY_BOOK, null])
  })

  test('the latest Book replaces the one before', () => {
    const store = memoryStore()

    rememberLastBook('papa', HOME_BUILD, store)
    rememberLastBook('papa', FAMILY_BOOK, store)

    expect(lastBookOf('papa', store)).toBe(FAMILY_BOOK)
  })

  test('is a plain setting beside the others, one key per Member', () => {
    const store = memoryStore()

    rememberLastBook('papa', HOME_BUILD, store)

    expect([...store.map]).toEqual([['fem.lastBook:papa', HOME_BUILD]])
  })

  test('survives a reload', async () => {
    const name = `device-last-book-${Date.now()}`
    const open = () => new ExpenseDb(name, { indexedDB, IDBKeyRange }, `${name}-legacy`)
    await loadDeviceSettings(open(), memoryStore())

    rememberLastBook('papa', HOME_BUILD)
    await deviceSettingsSaved()
    await loadDeviceSettings(open(), memoryStore())

    expect([lastBookOf('papa'), lastBookOf('riya')]).toEqual([HOME_BUILD, null])
  })

  test('a phone whose storage is blocked simply has no history', () => {
    const blocked: DeviceStore = {
      getItem: () => {
        throw new Error('SecurityError')
      },
      setItem: () => {
        throw new Error('SecurityError')
      },
      removeItem: () => {},
    }

    rememberLastBook('papa', HOME_BUILD, blocked)

    expect(lastBookOf('papa', blocked)).toBeNull()
  })
})
