import { type AttributeNode, type DirectiveNode, ElementTypes, type ElementNode, type NodeTransform, NodeTypes, type SimpleExpressionNode } from '@vue/compiler-core'
import { sourceAt } from './markup'

export type VueMode = 'tag' | 'strip' | 'off'

let mode: VueMode = 'tag'
let root = process.cwd()

export function setVueMode(next: VueMode, at = root): void {
  mode = next
  root = at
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

function hasAttribute(node: ElementNode, name: string): boolean {
  return node.props.some((p) => p.type === NodeTypes.ATTRIBUTE && p.name === name)
}

export function vueNodeTransform(prefix = 'data-nim', force?: VueMode): NodeTransform {
  return (node, context) => {
    if (node.type !== NodeTypes.ELEMENT) return
    const current = force ?? mode
    if (current === 'strip') {
      node.props = node.props.filter((p) => !prefixedProp(p, prefix))
      return
    }
    if (current !== 'tag') return
    const src = `${prefix}-src`
    if (context.filename && node.tagType === ElementTypes.ELEMENT && !hasAttribute(node, src)) {
      const content = sourceAt(root, context.filename, node.loc.start.line, node.loc.start.column)
      node.props.push({ type: NodeTypes.ATTRIBUTE, name: src, value: { type: NodeTypes.TEXT, content, loc: node.loc }, loc: node.loc, nameLoc: node.loc })
    }
    const click = `${prefix}-click`
    if (!hasClick(node) || hasAttribute(node, click)) return
    node.props.push({ type: NodeTypes.ATTRIBUTE, name: click, value: undefined, loc: node.loc, nameLoc: node.loc })
  }
}
