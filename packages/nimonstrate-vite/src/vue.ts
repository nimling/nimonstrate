import { type AttributeNode, type DirectiveNode, type ElementNode, type NodeTransform, NodeTypes, type SimpleExpressionNode } from '@vue/compiler-core'

export type VueMode = 'tag' | 'strip' | 'off'

let mode: VueMode = 'tag'

export function setVueMode(next: VueMode): void {
  mode = next
}

function argName(dir: DirectiveNode): string {
  const arg = dir.arg as SimpleExpressionNode | undefined
  return arg && arg.type === NodeTypes.SIMPLE_EXPRESSION && arg.isStatic ? arg.content : ''
}

function prefixedProp(prop: AttributeNode | DirectiveNode, prefix: string): boolean {
  const name = prop.type === NodeTypes.ATTRIBUTE ? prop.name : prop.name === 'bind' ? argName(prop) : ''
  return name === prefix || name.startsWith(`${prefix}-`)
}

function hasClick(node: ElementNode): boolean {
  return node.props.some((p) => p.type === NodeTypes.DIRECTIVE && p.name === 'on' && argName(p) === 'click')
}

export function vueNodeTransform(prefix = 'data-nim', force?: VueMode): NodeTransform {
  return (node) => {
    if (node.type !== NodeTypes.ELEMENT) return
    const current = force ?? mode
    if (current === 'strip') {
      node.props = node.props.filter((p) => !prefixedProp(p, prefix))
      return
    }
    if (current !== 'tag' || !hasClick(node)) return
    const click = `${prefix}-click`
    if (node.props.some((p) => p.type === NodeTypes.ATTRIBUTE && p.name === click)) return
    node.props.push({ type: NodeTypes.ATTRIBUTE, name: click, value: undefined, loc: node.loc, nameLoc: node.loc })
  }
}
