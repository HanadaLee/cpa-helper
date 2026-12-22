const HTTP_METHOD_PREFIX = /^(?:GET|POST|PUT|PATCH|DELETE|HEAD|OPTIONS)\s+/i

export function usageEndpointLabel(endpoint: string): string {
  const path = endpoint.replace(HTTP_METHOD_PREFIX, '').trim()
  return path || endpoint
}
