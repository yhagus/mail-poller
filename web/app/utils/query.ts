import type { LocationQuery } from 'vue-router'

/** Where a page of the dashboard is, with what its address says about the page. */
export type PageLocation = { path: string, query: Record<string, string> }

/** Reads one query parameter. The API accepts each one only once, so the first counts. */
export function readParameter(query: LocationQuery, name: string): string {
  const value = query[name]
  const first = Array.isArray(value) ? value[0] : value
  return first ?? ''
}

/** Leaves out empty parameters, to keep addresses short. */
export function withoutEmpty(parameters: Record<string, string>): Record<string, string> {
  return Object.fromEntries(Object.entries(parameters).filter(([, value]) => value !== ''))
}
