/**
 * The Payee text rules (GLOSSARY: Payee), in one place for the form, Scan,
 * Payee suggestions and Admin Mode's Payee totals: how a Payee is tidied,
 * when two are the same Payee, and how long one may be.
 */

/** The longest Payee the Ledger takes, in characters (pkg/ledger MaxPayeeLength). */
export const MAX_PAYEE = 80

/**
 * A Payee as the server keeps it: trimmed, with the spaces inside it
 * collapsed to one; undefined when blank or absent (none).
 */
export function normalisePayee(value: string | null | undefined): string | undefined {
  const payee = (value ?? '').trim().split(/\s+/).join(' ')
  return payee === '' ? undefined : payee
}

/** A Payee's grouping key: Payees that differ only in capitals or spacing are one; '' for none. */
export const payeeKey = (payee: string | null | undefined) => (normalisePayee(payee) ?? '').toLowerCase()

/**
 * `value` tidied (normalisePayee) and held to MAX_PAYEE characters, counted
 * in code points as the server counts them: `payee` is what fits (tidied
 * again in case the cut left a space at the end), `tooLong` whether
 * anything had to be cut.
 */
export function fitPayee(value: string | null | undefined): { payee: string | undefined; tooLong: boolean } {
  const characters = [...(normalisePayee(value) ?? '')]
  return { payee: normalisePayee(characters.slice(0, MAX_PAYEE).join('')), tooLong: characters.length > MAX_PAYEE }
}
