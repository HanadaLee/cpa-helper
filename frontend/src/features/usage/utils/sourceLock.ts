export interface SourceFilterOption {
  label: string
  value: string
}

export function withLockedSourceOption(
  options: SourceFilterOption[],
  sourceKey: string | null,
  sourceLabel: string | null,
  t: (zh: string, en: string) => string,
): SourceFilterOption[] {
  if (!sourceKey || options.some(option => option.value === sourceKey)) return options
  const label = sourceLabel?.trim() || t('已锁定来源', 'Locked source')
  return [{ label, value: sourceKey }, ...options]
}
