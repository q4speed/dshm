declare module 'semver' {
  export function valid(s: string): string | null
  export function validRange(s: string): string | null
  export function gt(a: string, b: string): boolean
  export function inc(a: string, release: 'patch'): string | null
}
