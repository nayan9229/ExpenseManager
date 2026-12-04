import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { describe, expect, test } from 'vitest'
import { envExampleNames, goEnvNames, isPlatformVariable, readmeEnvNames } from './envDocs.ts'

const root = new URL('..', import.meta.url).pathname
const read = (path: string) => readFileSync(join(root, path), 'utf8')

function goSources(dir: string): string[] {
  return readdirSync(join(root, dir), { recursive: true, encoding: 'utf8' })
    .filter((f) => f.endsWith('.go') && !f.endsWith('_test.go'))
    .map((f) => read(join(dir, f)))
}

describe('environment variables', () => {
  test('.env.example names the variables in the order a reader meets them', () => {
    expect(envExampleNames(read('.env.example'))).toEqual([
      'FAMILY_ACCESS_CODE',
      'JWT_SECRET',
      'GOOGLE_CLIENT_ID',
      'GOOGLE_CLIENT_SECRET',
      'GOOGLE_REFRESH_TOKEN',
      'BLOB_STORE_ID',
      'GOOGLE_DRIVE_FOLDER_ID',
      'GOOGLE_SHEET_ID',
      'BLOB_STORE_ID',
      'GEMINI_API_KEY',
      'GEMINI_MODEL',
    ])
  })

  test('the README documents exactly the variables in .env.example, in the same order', () => {
    expect(readmeEnvNames(read('README.md'))).toEqual(envExampleNames(read('.env.example')))
  })

  test('the backend reads exactly the variables in .env.example, plus the ones Vercel sets itself', () => {
    const adminSet = goEnvNames([...goSources('pkg'), ...goSources('api')]).filter((name) => !isPlatformVariable(name))
    expect(adminSet.sort()).toEqual(envExampleNames(read('.env.example')).sort())
  })

  test('only the variables Vercel sets on a deployment are platform variables', () => {
    expect(['VERCEL', 'VERCEL_ENV', 'VERCEL_URL', 'VERCEL_OIDC_TOKEN'].filter(isPlatformVariable)).toEqual([
      'VERCEL',
      'VERCEL_ENV',
      'VERCEL_URL',
      'VERCEL_OIDC_TOKEN',
    ])
    expect(['BLOB_STORE_ID', 'GOOGLE_REFRESH_TOKEN', 'JWT_SECRET', 'VERCELISH', 'MY_VERCEL_ENV'].filter(isPlatformVariable)).toEqual([])
  })
})
