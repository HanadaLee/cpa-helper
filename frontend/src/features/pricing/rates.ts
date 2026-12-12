export type RatePrefix = '' | 'long_context_' | 'peak_' | 'long_context_peak_'

export function billingUnitForModel(model: string): 'token' | 'request' {
  return model.trim().toLowerCase().includes('image') ? 'request' : 'token'
}
