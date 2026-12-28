import { groups, type Feature } from '@/shared/navigation'
export function registry(features: Record<string, Feature>) {
  const ids = new Set<string>(['not-found'])
  const messages: Record<string, Record<string, string>> = {}
  const items = Object.entries(features).flatMap(([file, feature]) => {
    const name = file.split('/').at(-2)
    if (!name || !/^[a-z][a-z0-9-]*$/.test(name) || Object.hasOwn(messages, name))
      throw new Error('Invalid module ' + file)
    messages[name] = feature.messages
    return feature.items.map((item) => {
      if (
        ids.has(item.id) ||
        !/^[a-z][a-z0-9-]*$/.test(item.id) ||
        !groups.includes(item.group) ||
        !Object.hasOwn(feature.messages, item.label) ||
        !feature.messages[item.label] ||
        !Number.isFinite(item.order)
      )
        throw new Error('Invalid or duplicate navigation ' + file + ' ' + item.id)
      ids.add(item.id)
      return { ...item, label: 'features.' + name + '.' + item.label }
    })
  })
  const sections = groups
    .map((key) => ({
      key,
      items: items
        .filter((i) => i.group === key)
        .sort((a, b) => a.order - b.order || a.id.localeCompare(b.id)),
    }))
    .filter((section) => section.items.length)
  return { sections, pages: sections.flatMap((section) => section.items), messages }
}
