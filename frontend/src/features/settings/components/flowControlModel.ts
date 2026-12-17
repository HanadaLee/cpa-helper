import type { CPAFlowControlRule } from '../api/settingsApi'

export const flowStageOptions = ['request', 'attempt'] as const
export const flowGroupDimensions = ['key', 'model', 'account', 'provider', 'auth-kind'] as const

const scopeDimensions: Record<string, string[]> = {
  global: [],
  key: ['key'],
  model: ['model'],
  'key-model': ['key', 'model'],
  provider: ['provider'],
  account: ['account'],
  'account-model': ['account', 'model'],
  'key-account': ['key', 'account'],
  'key-account-model': ['key', 'account', 'model'],
  custom: [],
}

export function flowRuleDimensions(rule: CPAFlowControlRule): string[] {
  if (Array.isArray(rule['group-by'])) return [...rule['group-by']]
  return [...(scopeDimensions[rule.scope ?? ''] ?? [])]
}

export function flowRuleAllowedDimensions(stage: string): string[] {
  return stage === 'request' ? ['key', 'model'] : [...flowGroupDimensions]
}

export function nextFlowRule(rules: CPAFlowControlRule[]): CPAFlowControlRule {
  let index = 1
  while (rules.some(rule => rule.id === `rule-${index}`)) index += 1
  return {
    id: `rule-${index}`,
    stage: 'attempt',
    scope: 'custom',
    'group-by': ['account'],
    'max-concurrent': 1,
  }
}

export function flowRuleSelection(rule: CPAFlowControlRule, plural: 'keys' | 'models' | 'accounts'): string[] | undefined {
  const singular = plural === 'keys' ? 'key' : plural === 'models' ? 'model' : 'account'
  if (Array.isArray(rule[plural])) return [...rule[plural] as string[]]
  const legacy = rule[singular]
  return typeof legacy === 'string' && legacy && legacy !== '*' ? [legacy] : undefined
}

export function withFlowRuleSelection(
  rule: CPAFlowControlRule,
  plural: 'keys' | 'models' | 'accounts',
  value: string[] | undefined,
): CPAFlowControlRule {
  const singular = plural === 'keys' ? 'key' : plural === 'models' ? 'model' : 'account'
  const next: CPAFlowControlRule = { ...rule }
  delete next[singular]
  if (value === undefined) delete next[plural]
  else next[plural] = value
  return next
}

export function withFlowRuleStage(rule: CPAFlowControlRule, stage: string): CPAFlowControlRule {
  const allowed = new Set(flowRuleAllowedDimensions(stage))
  const next: CPAFlowControlRule = {
    ...rule,
    stage,
    scope: 'custom',
    'group-by': flowRuleDimensions(rule).filter(dimension => allowed.has(dimension)),
  }
  if (stage === 'request') {
    delete next.account
    delete next.accounts
    delete next.provider
    delete next['auth-kind']
    delete next.credential
    const models = flowRuleSelection(next, 'models')
    if (models?.some(model => model.includes('::'))) {
      delete next.models
      delete next.model
    }
  }
  return next
}

export function withFlowRuleDimension(rule: CPAFlowControlRule, dimension: string, separate: boolean): CPAFlowControlRule {
  const current = flowRuleDimensions(rule)
  const next = separate
    ? [...new Set([...current, dimension])]
    : current.filter(value => value !== dimension)
  return { ...rule, scope: 'custom', 'group-by': next }
}
