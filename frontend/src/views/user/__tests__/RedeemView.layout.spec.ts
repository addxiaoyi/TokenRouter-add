import { describe, expect, it } from 'vitest'
import ts from 'typescript'
import {
  attribute,
  classes,
  directive,
  nodes,
  parseScript,
  parseVue,
} from '@/__tests__/helpers/sourceSyntax'

// RedeemView.layout.spec.ts verifies the redemption page's ceremonial desk layout and
// content placement through parsed elements. The top redemption panel sits centered on
// the open canvas above a lower asymmetric grid separating activity history (with
// pagination and hairline list rows) from the active subscription folio.

// Element ownership and parsed expressions identify the rendered regions while
// allowing source formatting to change independently of responsive layout rules.
const view = parseVue('views/user/RedeemView.vue')

// templateExpressions collects interpolation and directive expressions from the
// template ownership tree. Recursing through element children includes visible
// translation calls even when no directive is attached to their containing tag.
function templateExpressions(children: NonNullable<typeof view.template>['children']): string[] {
  return children.flatMap((child) => {
    if (child.type === 5 && child.content.type === 4) return [child.content.content]
    if (child.type !== 1) return []
    return [
      ...child.props.flatMap((prop) =>
        prop.type === 7 && prop.exp?.type === 4 ? [prop.exp.content] : [],
      ),
      ...templateExpressions(child.children),
    ]
  })
}

describe('RedeemView responsive layout', () => {
  // Desktop redemption centers the top redemption desk above an open editorial ledger
  // and keeps pagination inside the history section with hairline row dividers.
  it('centers the ceremonial desk above an open history ledger', () => {
    const layout = view.elements.find((element) => element.tag === 'AppLayout')!
    expect(attribute(layout, 'fit-viewport')).toBeUndefined()
    const panel = view.elements.find(
      (element) => attribute(element, 'data-testid') === 'redeem-panel',
    )!
    expect(classes(panel)).toEqual(expect.arrayContaining(['mx-auto', 'max-w-3xl']))

    const history = view.elements.find(
      (element) => attribute(element, 'data-testid') === 'redeem-history',
    )!
    const asymmetricGrid = view.elements.find((element) => element.children.includes(history))
    expect(asymmetricGrid?.type).toBe(1)
    if (!asymmetricGrid || asymmetricGrid.type !== 1) throw new Error('Missing asymmetric grid')
    expect(classes(asymmetricGrid)).toEqual(
      expect.arrayContaining([
        'grid',
        'max-w-5xl',
        'lg:grid-cols-[minmax(0,1.45fr)_minmax(18rem,0.85fr)]',
      ]),
    )
    expect(history.children.some((child) => child.type === 1 && child.tag === 'Pagination')).toBe(
      true,
    )
    const historyList = view.elements.find((element) => element.tag === 'ul')!
    const classValues = nodes(
      parseScript(directive(historyList, 'bind', 'class')!),
      ts.isStringLiteral,
    ).flatMap((node) => node.text.split(/\s+/))
    expect(classValues).toEqual(expect.arrayContaining(['divide-y', 'divide-black/[0.06]']))
  })

  // Active subscriptions occupy the sticky companion folio beside redemption activity.
  // The folio delegates subscription rows to the same reusable list component used elsewhere.
  it('shows active subscriptions in the sticky companion column on wide screens', () => {
    const subscriptions = view.elements.find(
      (element) => attribute(element, 'data-testid') === 'redeem-subscriptions',
    )!
    expect(classes(subscriptions)).toEqual(expect.arrayContaining(['washi-folio', 'lg:sticky']))
    expect(
      subscriptions.children.some(
        (child) => child.type === 1 && child.tag === 'SubscriptionUsageList',
      ),
    ).toBe(true)
  })

  // Redemption guidance and contact settings are absent from the account workflow.
  // The template and script therefore contain no references that would restore those supplementary sections.
  it('omits supplementary redeem guidance', () => {
    const expressions = templateExpressions(view.template!.children)
    const literals = [
      ...nodes(view.script, ts.isStringLiteral).map((node) => node.text),
      ...expressions.flatMap((expression) =>
        nodes(parseScript(expression), ts.isStringLiteral).map((node) => node.text),
      ),
    ]
    expect(literals).not.toContain('redeem.redeemCodeHint')
    expect(literals).not.toContain('redeem.aboutCodes')
    const identifiers = nodes(view.script, ts.isIdentifier).map((node) => node.text)
    expect(identifiers).not.toContain('contactInfo')
    expect(identifiers).not.toContain('authAPI')
  })
})
