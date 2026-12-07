// Conversion between the stored definition (what the engine executes) and the
// canvas (what the user sees).
//
// The stored document is the source of truth. The canvas is a view of it plus
// two things the engine does not care about: positions and edge labels. Keeping
// the conversion in one file means the editor cannot invent a shape the API
// will reject.

const NODE_W = 250
const NODE_H = 96

let counter = 0

export function newNodeId(type) {
  counter += 1
  const stamp = Date.now().toString(36)
  return `${type}_${stamp}_${counter}`
}

// autoLayout places nodes in layers by distance from the trigger. It only runs
// for graphs that have never been positioned — a hand-placed layout is never
// overwritten.
function autoLayout(def) {
  const adjacency = new Map()
  for (const edge of def.edges || []) {
    if (!adjacency.has(edge.from)) adjacency.set(edge.from, [])
    adjacency.get(edge.from).push(edge.to)
  }

  const trigger = (def.nodes || []).find((n) => n.type === 'trigger')
  const depth = new Map()
  const queue = trigger ? [trigger.id] : []
  if (trigger) depth.set(trigger.id, 0)

  while (queue.length) {
    const current = queue.shift()
    for (const next of adjacency.get(current) || []) {
      if (!depth.has(next)) {
        depth.set(next, (depth.get(current) || 0) + 1)
        queue.push(next)
      }
    }
  }

  const rows = new Map()
  const positions = new Map()
  let orphanColumn = 0
  for (const node of def.nodes || []) {
    let d = depth.get(node.id)
    if (d === undefined) {
      // Unreachable nodes still need a place to sit, or they pile up at 0,0 and
      // look like they vanished.
      d = orphanColumn + 1
      orphanColumn += 1
    }
    const row = rows.get(d) || 0
    rows.set(d, row + 1)
    positions.set(node.id, { x: 60 + d * (NODE_W + 90), y: 60 + row * (NODE_H + 40) })
  }
  return positions
}

export function definitionToFlow(def) {
  const positions = autoLayout(def)

  const nodes = (def.nodes || []).map((node) => ({
    id: node.id,
    type: 'tract',
    position: node.position || positions.get(node.id) || { x: 60, y: 60 },
    data: {
      ...node,
      configText: node.config ? JSON.stringify(node.config, null, 2) : '',
    },
  }))

  const edges = (def.edges || []).map((edge) => ({
    id: `${edge.from}->${edge.to}`,
    source: edge.from,
    target: edge.to,
    label: edge.condition || '',
    data: { condition: edge.condition || '' },
    animated: false,
  }))

  return { nodes, edges }
}

// flowToDefinition rebuilds the API payload. It returns an error instead of a
// silently wrong document when a config block is not valid JSON.
export function flowToDefinition(nodes, edges, { name }) {
  const outNodes = []
  for (const node of nodes) {
    const { configText, ...rest } = node.data
    const converted = {
      id: node.id,
      type: rest.type,
      name: rest.name || undefined,
      position: { x: Math.round(node.position.x), y: Math.round(node.position.y) },
    }
    if (rest.type === 'action') {
      converted.activity = rest.activity || ''
      if (rest.compensate) converted.compensate = rest.compensate
    }
    if (rest.type === 'condition' && rest.condition) {
      converted.condition = rest.condition
    }
    if (rest.type === 'delay') {
      converted.duration = Number(rest.duration) || 0
    }
    if (rest.retry && (rest.retry.max_attempts || rest.retry.backoff)) {
      converted.retry = {
        max_attempts: Number(rest.retry.max_attempts) || 0,
        backoff: Number(rest.retry.backoff) || 0,
      }
    }
    if (configText && configText.trim()) {
      try {
        converted.config = JSON.parse(configText)
      } catch (err) {
        throw new Error(`node "${node.id}": config is not valid JSON (${err.message})`)
      }
    }
    outNodes.push(converted)
  }

  const outEdges = edges.map((edge) => ({
    from: edge.source,
    to: edge.target,
    condition: edge.data?.condition || undefined,
    label: edge.data?.condition || undefined,
  }))

  return { name, nodes: outNodes, edges: outEdges }
}

// describeNode is the one-line summary shown on the canvas.
export function describeNode(node) {
  switch (node.type) {
    case 'trigger':
      return 'entry point'
    case 'action':
      return node.activity ? `calls ${node.activity}` : 'no activity selected'
    case 'condition':
      return 'branches on a condition'
    case 'delay':
      return node.duration ? `waits ${formatDuration(node.duration)}` : 'no duration'
    default:
      return node.type || 'unknown'
  }
}

export function formatDuration(nanos) {
  if (!nanos) return '0s'
  const ms = nanos / 1e6
  if (ms < 1000) return `${Math.round(ms)}ms`
  const seconds = ms / 1000
  if (seconds < 60) return `${Math.round(seconds * 10) / 10}s`
  const minutes = seconds / 60
  if (minutes < 60) return `${Math.round(minutes * 10) / 10}min`
  return `${Math.round((minutes / 60) * 10) / 10}h`
}
