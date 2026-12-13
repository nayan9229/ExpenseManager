import { afterEach, describe, expect, test } from 'vitest'
import { FAMILY_BOOK, currentBook, onCurrentBookChange, setCurrentBook, withBook } from './book'

afterEach(() => setCurrentBook(FAMILY_BOOK))

describe('the current Book', () => {
  test('is Family until another Book is opened', () => {
    expect(currentBook()).toBe('family')
  })

  test('becomes the Book that was opened, and tells whoever is listening once per change', () => {
    const heard: string[] = []
    const stop = onCurrentBookChange(() => heard.push(currentBook()))

    setCurrentBook('folder-home-build')
    setCurrentBook('folder-home-build')
    setCurrentBook(FAMILY_BOOK)
    stop()
    setCurrentBook('folder-home-build')

    expect(heard).toEqual(['folder-home-build', 'family'])
    expect(currentBook()).toBe('folder-home-build')
  })
})

describe('an address for a Book', () => {
  test('Family’s is the address as it always was: no book parameter', () => {
    expect(withBook('/api/expenses', FAMILY_BOOK)).toBe('/api/expenses')
    expect(withBook('/api/expenses?from=2026-10-01&to=2026-10-31', FAMILY_BOOK)).toBe('/api/expenses?from=2026-10-01&to=2026-10-31')
  })

  test('any other Book’s names its Drive folder ID in a book parameter, after whatever the address already carries', () => {
    expect(withBook('/api/bootstrap', '1AbC_def-9')).toBe('/api/bootstrap?book=1AbC_def-9')
    expect(withBook('/api/receipt?id=f1&thumb=1', '1AbC_def-9')).toBe('/api/receipt?id=f1&thumb=1&book=1AbC_def-9')
  })

  test('the folder ID is encoded', () => {
    expect(withBook('/api/ocr', 'a b&c')).toBe('/api/ocr?book=a%20b%26c')
  })
})
