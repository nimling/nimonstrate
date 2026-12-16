export const itemsURL = '/api/items'

export function listed(names: string[]): { name: string }[] {
  return names.map((name) => ({ name }))
}
