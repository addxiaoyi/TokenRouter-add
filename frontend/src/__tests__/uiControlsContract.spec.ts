import { describe, expect, it } from 'vitest'
import { existsSync, readFileSync, readdirSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { parse } from 'vue/compiler-sfc'

// uiControlsContract.spec.ts enforces shared browser control, external-link safety,
// scoped dark-mode, and startup store import conventions across production frontend
// sources. Parsed SFC blocks distinguish actual templates and scoped styles from
// scripts or comments so future changes cannot reintroduce native select/details
// controls, unsafe target=_blank links, root-leaking dark rules, or startup API
// barrel imports.

// root locates frontend/src whether Vitest runs from the repository or frontend directory.
const root = existsSync(resolve(process.cwd(), 'src/views'))
  ? resolve(process.cwd(), 'src')
  : resolve(process.cwd(), 'frontend/src')

// vueFiles recursively collects production Vue SFCs while skipping test directories.
function vueFiles(dir: string): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    if (entry.name === '__tests__') return []
    const full = join(dir, entry.name)
    if (entry.isDirectory()) return vueFiles(full)
    return full.endsWith('.vue') ? [full] : []
  })
}

// stripHtmlComments removes HTML comment blocks before checking template element tags.
function stripHtmlComments(template: string): string {
  return template.replace(/<!--[\s\S]*?-->/g, '')
}

describe('shared UI controls and scoped dark-mode contract', () => {
  // Native select and details elements diverge from the project theme, keyboard
  // behavior, and collapse transitions. Every production Vue template must use
  // Select.vue and Disclosure.vue instead of raw browser elements.
  it('uses shared Select and Disclosure components instead of native select or details tags', () => {
    const violations: string[] = []
    for (const file of vueFiles(root)) {
      const source = readFileSync(file, 'utf8')
      const { descriptor } = parse(source, { filename: file })
      const template = descriptor.template ? stripHtmlComments(descriptor.template.content) : ''
      if (/<(?:select|details)(?=[\s/>])/.test(template)) {
        violations.push(file.slice(root.length + 1).replace(/\\/g, '/'))
      }
    }
    expect(violations).toEqual([])
  })

  // Vue compiles :global(.dark) inside scoped styles into an unscoped .dark selector
  // that leaks component styles onto the page root. Scoped dark rules must use .dark
  // descendant selectors instead.
  it('forbids :global(.dark) selectors inside scoped Vue style blocks', () => {
    const violations: string[] = []
    for (const file of vueFiles(root)) {
      const source = readFileSync(file, 'utf8')
      const { descriptor } = parse(source, { filename: file })
      for (const style of descriptor.styles) {
        if (style.scoped && /:global\(\s*\.dark\b/.test(style.content)) {
          violations.push(file.slice(root.length + 1).replace(/\\/g, '/'))
        }
      }
    }
    expect(violations).toEqual([])
  })

  // Opening an external link in a new browsing context without noopener exposes
  // window.opener to the target document. Every target="_blank" anchor in production
  // templates must declare noopener in its rel attribute.
  it('requires rel noopener on every target=_blank link in production templates', () => {
    const violations: string[] = []
    for (const file of vueFiles(root)) {
      const source = readFileSync(file, 'utf8')
      const { descriptor } = parse(source, { filename: file })
      const template = descriptor.template ? stripHtmlComments(descriptor.template.content) : ''
      const matches = template.match(/<a\b[^>]*\btarget=(['"])_blank\1[^>]*>/gi) ?? []
      for (const tag of matches) {
        if (!/\brel=(['"])[^'"]*\bnoopener\b[^'"]*\1/i.test(tag)) {
          violations.push(file.slice(root.length + 1).replace(/\\/g, '/'))
        }
      }
    }
    expect(violations).toEqual([])
  })

  // Startup Pinia stores sit in the initial application module graph for every visitor.
  // Importing the @/api barrel or static runtime modules from @/api/admin would drag
  // administrator API clients into non-admin initial page preloads.
  it('prevents startup stores from statically importing the @/api barrel or admin runtime APIs', () => {
    const startupStores = [
      'stores/auth.ts',
      'stores/announcements.ts',
      'stores/adminSettings.ts',
      'stores/app.ts',
    ]
    const violations: string[] = []
    for (const relPath of startupStores) {
      const source = readFileSync(join(root, relPath), 'utf8')
      const importStatements = source.match(/^import\s+(?!type\b)[\s\S]*?from\s+['"][^'"]+['"]/gm)
      for (const stmt of importStatements ?? []) {
        if (
          /from\s+['"]@\/api['"]/.test(stmt) ||
          /from\s+['"]@\/api\/admin(?:\/[^'"]+)?['"]/.test(stmt)
        ) {
          violations.push(`${relPath}: ${stmt.replace(/\s+/g, ' ')}`)
        }
      }
    }
    expect(violations).toEqual([])
  })
})
