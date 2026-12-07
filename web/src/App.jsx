import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import {
  ReactFlow,
  Background,
  Controls,
  MiniMap,
  Handle,
  Position,
  addEdge,
  useNodesState,
  useEdgesState,
} from '@xyflow/react'
import '@xyflow/react/dist/style.css'

import { api, ApiError, getApiKey, setApiKey } from './api'
import { definitionToFlow, flowToDefinition, describeNode, newNodeId, formatDuration } from './graph'

const nodeTypes = { tract: TractNode }

function TractNode({ data, selected }) {
  return (
    <div className={`node node--${data.type}${selected ? ' is-selected' : ''}`}>
      <Handle type="target" position={Position.Left} />
      <div className="node__type">{data.type}</div>
      <div className="node__title">{data.name || data.id}</div>
      <div className="node__sub">{describeNode(data)}</div>
      <Handle type="source" position={Position.Right} />
    </div>
  )
}

const BLANK_TRIGGER = () => ({
  id: 'start',
  type: 'trigger',
  name: 'start',
  position: { x: 80, y: 140 },
})

export default function App() {
  const [defs, setDefs] = useState([])
  const [def, setDef] = useState(null)
  const [nodes, setNodes, onNodesChange] = useNodesState([])
  const [edges, setEdges, onEdgesChange] = useEdgesState([])
  const [selected, setSelected] = useState(null)
  const [activities, setActivities] = useState([])
  const [problems, setProblems] = useState([])
  const [dirty, setDirty] = useState(false)
  const [busy, setBusy] = useState(false)
  const [notice, setNotice] = useState(null)
  const [needKey, setNeedKey] = useState(!getApiKey())
  const [runs, setRuns] = useState([])
  const [activeRun, setActiveRun] = useState(null)
  const [steps, setSteps] = useState([])
  const [runForm, setRunForm] = useState({ open: false, input: '{}', execute: 'inline' })

  const validationTimer = useRef(null)

  const fail = useCallback((err) => {
    if (err instanceof ApiError && err.status === 401) {
      setNeedKey(true)
      return
    }
    setNotice({ kind: 'error', text: err.message })
  }, [])

  const refreshList = useCallback(async () => {
    try {
      setDefs(await api.listWorkflows())
    } catch (err) {
      fail(err)
    }
  }, [fail])

  useEffect(() => {
    if (needKey) return
    api
      .activities()
      .then((res) => setActivities(res.activities || []))
      .catch(fail)
    refreshList()
  }, [needKey, refreshList, fail])

  const open = useCallback(
    async (id) => {
      try {
        const next = await api.getWorkflow(id)
        setDef(next)
        const flow = definitionToFlow(next)
        setNodes(flow.nodes)
        setEdges(flow.edges)
        setSelected(null)
        setProblems([])
        setDirty(false)
        setActiveRun(null)
        setSteps([])
        const list = await api.listRuns(id)
        setRuns(list || [])
      } catch (err) {
        fail(err)
      }
    },
    [setNodes, setEdges, fail],
  )

  // Live validation. It calls the server instead of reimplementing the rules in
  // JavaScript: a second validator would drift, and a validator that lies is
  // worse than none.
  useEffect(() => {
    if (!def || nodes.length === 0) {
      setProblems([])
      return
    }
    clearTimeout(validationTimer.current)
    validationTimer.current = setTimeout(async () => {
      try {
        const graph = flowToDefinition(nodes, edges, { name: def.name })
        const report = await api.validate(graph)
        setProblems(report.valid ? [] : report.problems || [])
      } catch (err) {
        if (err instanceof ApiError && err.status === 401) setNeedKey(true)
      }
    }, 500)
    return () => clearTimeout(validationTimer.current)
  }, [nodes, edges, def])

  const currentGraph = useCallback(() => {
    return flowToDefinition(nodes, edges, { name: def?.name || 'untitled' })
  }, [nodes, edges, def])

  const createWorkflow = async () => {
    setBusy(true)
    try {
      const created = await api.createWorkflow({
        name: `flow_${new Date().toISOString().slice(0, 16).replace(/[:T]/g, '')}`,
        nodes: [BLANK_TRIGGER()],
        edges: [],
      })
      await refreshList()
      await open(created.workflow_id)
    } catch (err) {
      fail(err)
    } finally {
      setBusy(false)
    }
  }

  const save = async () => {
    if (!def) return
    setBusy(true)
    try {
      const graph = currentGraph()
      const saved =
        def.status === 'draft'
          ? await api.updateWorkflow(def.workflow_id, graph)
          : await api.createVersion(def.workflow_id, graph)
      setDef(saved)
      setDirty(false)
      setNotice({ kind: 'ok', text: `saved v${saved.version} (${saved.status})` })
      await refreshList()
    } catch (err) {
      fail(err)
    } finally {
      setBusy(false)
    }
  }

  const publish = async () => {
    if (!def) return
    setBusy(true)
    try {
      const published = await api.publish(def.workflow_id)
      setDef(published)
      setNotice({ kind: 'ok', text: `v${published.version} published` })
      await refreshList()
    } catch (err) {
      fail(err)
    } finally {
      setBusy(false)
    }
  }

  const newVersion = async () => {
    if (!def) return
    setBusy(true)
    try {
      const created = await api.createVersion(def.workflow_id, currentGraph())
      await refreshList()
      await open(created.workflow_id)
      setNotice({ kind: 'ok', text: `v${created.version} opened as draft` })
    } catch (err) {
      fail(err)
    } finally {
      setBusy(false)
    }
  }

  const startRun = async () => {
    if (!def) return
    let parsed = {}
    try {
      parsed = runForm.input.trim() ? JSON.parse(runForm.input) : {}
    } catch {
      setNotice({ kind: 'error', text: 'run input is not valid JSON' })
      return
    }
    setBusy(true)
    try {
      const run = await api.startRun(def.workflow_id, {
        input: parsed,
        execute: runForm.execute,
      })
      setRunForm((f) => ({ ...f, open: false }))
      const list = await api.listRuns(def.workflow_id)
      setRuns(list || [])
      setActiveRun(run)
      setSteps(await api.steps(run.run_id))
      setNotice({ kind: 'ok', text: `run ${run.status}` })
    } catch (err) {
      fail(err)
    } finally {
      setBusy(false)
    }
  }

  const inspectRun = async (runId) => {
    try {
      setActiveRun(await api.getRun(runId))
      setSteps(await api.steps(runId))
    } catch (err) {
      fail(err)
    }
  }

  const cancelRun = async () => {
    if (!activeRun) return
    try {
      setActiveRun(await api.cancelRun(activeRun.run_id))
    } catch (err) {
      fail(err)
    }
  }

  const resumeRun = async () => {
    if (!activeRun) return
    try {
      setActiveRun(await api.resumeRun(activeRun.run_id))
      setNotice({ kind: 'ok', text: 'lease released; a worker will pick it up' })
    } catch (err) {
      fail(err)
    }
  }

  const onConnect = useCallback(
    (params) => {
      setEdges((current) =>
        addEdge({ ...params, id: `${params.source}->${params.target}`, data: { condition: '' } }, current),
      )
      setDirty(true)
    },
    [setEdges],
  )

  const addNode = (type) => {
    const id = newNodeId(type)
    const anchor = selected?.kind === 'node' ? nodes.find((n) => n.id === selected.id) : null
    const position = anchor
      ? { x: anchor.position.x + 320, y: anchor.position.y }
      : { x: 120 + nodes.length * 30, y: 120 + nodes.length * 40 }

    const base = { id, type, name: id, position }
    if (type === 'action') base.activity = activities[0] || ''
    if (type === 'delay') base.duration = 2000000000

    setNodes((current) => [
      ...current,
      {
        id,
        type: 'tract',
        position,
        data: { ...base, configText: '' },
      },
    ])
    if (anchor) {
      setEdges((current) => [
        ...current,
        {
          id: `${anchor.id}->${id}`,
          source: anchor.id,
          target: id,
          label: '',
          data: { condition: '' },
        },
      ])
    }
    setSelected({ kind: 'node', id })
    setDirty(true)
  }

  const updateNode = (id, patch) => {
    setNodes((current) =>
      current.map((n) => (n.id === id ? { ...n, data: { ...n.data, ...patch } } : n)),
    )
    setDirty(true)
  }

  const updateEdge = (id, condition) => {
    setEdges((current) =>
      current.map((e) =>
        e.id === id ? { ...e, label: condition, data: { ...e.data, condition } } : e,
      ),
    )
    setDirty(true)
  }

  const deleteSelected = () => {
    if (!selected) return
    if (selected.kind === 'node') {
      setNodes((current) => current.filter((n) => n.id !== selected.id))
      setEdges((current) =>
        current.filter((e) => e.source !== selected.id && e.target !== selected.id),
      )
    } else {
      setEdges((current) => current.filter((e) => e.id !== selected.id))
    }
    setSelected(null)
    setDirty(true)
  }

  const selectedNode = useMemo(
    () => (selected?.kind === 'node' ? nodes.find((n) => n.id === selected.id) : null),
    [selected, nodes],
  )
  const selectedEdge = useMemo(
    () => (selected?.kind === 'edge' ? edges.find((e) => e.id === selected.id) : null),
    [selected, edges],
  )

  const readOnly = def && def.status !== 'draft'

  if (needKey) {
    return <KeyGate onSubmit={() => { setNeedKey(false); setNotice(null) }} />
  }

  return (
    <div className="app">
      <header className="topbar">
        <div className="brand">
          <span className="brand__mark" />
          <span className="brand__name">Tract Studio</span>
        </div>
        <div className="topbar__meta">
          {def ? (
            <>
              <code>{def.workflow_id}</code>
              <span className={`pill pill--${def.status}`}>v{def.version} · {def.status}</span>
              {dirty && <span className="pill pill--dirty">unsaved</span>}
            </>
          ) : (
            <span className="muted">no workflow selected</span>
          )}
        </div>
        <div className="topbar__actions">
          <button onClick={createWorkflow} disabled={busy}>New</button>
          <button onClick={save} disabled={!def || busy || readOnly}>
            {def?.status === 'draft' ? 'Save draft' : 'Save as new version'}
          </button>
          <button className="primary" onClick={publish} disabled={!def || busy || def.status !== 'draft'}>
            Publish
          </button>
          <button onClick={newVersion} disabled={!def || busy}>New version</button>
          <button onClick={() => setRunForm((f) => ({ ...f, open: !f.open }))} disabled={!def || def.status !== 'active'}>
            Run
          </button>
        </div>
      </header>

      {notice && (
        <div className={`notice notice--${notice.kind}`} onClick={() => setNotice(null)}>
          {notice.text}
        </div>
      )}

      <div className="body">
        <aside className="sidebar">
          <div className="sidebar__title">Workflows</div>
          {defs.length === 0 && <div className="empty">nothing defined yet</div>}
          {defs.map((item) => (
            <button
              key={item.workflow_id}
              className={`wf${def?.workflow_id === item.workflow_id ? ' is-active' : ''}`}
              onClick={() => open(item.workflow_id)}
            >
              <span className="wf__name">{item.name}</span>
              <span className={`wf__status wf__status--${item.status}`}>v{item.version}</span>
            </button>
          ))}
        </aside>

        <main className="canvas">
          {!def && (
            <div className="canvas__empty">
              <h2>Design a financial flow</h2>
              <p>
                Create a workflow, drag steps onto the canvas, then publish it. Nothing can move
                money until a version is published.
              </p>
              <button className="primary" onClick={createWorkflow}>Create workflow</button>
            </div>
          )}

          {def && (
            <ReactFlow
              nodes={nodes}
              edges={edges}
              onNodesChange={(changes) => {
                onNodesChange(changes)
                if (changes.some((c) => c.type === 'position')) setDirty(true)
              }}
              onEdgesChange={onEdgesChange}
              onConnect={onConnect}
              onNodeClick={(_, node) => setSelected({ kind: 'node', id: node.id })}
              onEdgeClick={(_, edge) => setSelected({ kind: 'edge', id: edge.id })}
              onPaneClick={() => setSelected(null)}
              nodeTypes={nodeTypes}
              fitView
              nodesDraggable={!readOnly}
              nodesConnectable={!readOnly}
              edgesFocusable
              proOptions={{ hideAttribution: true }}
            >
              <Background gap={18} size={1} color="#e3e0d8" />
              <Controls showInteractive={false} />
              <MiniMap pannable zoomable nodeColor="#c9a37a" maskColor="rgba(251,250,248,0.75)" />
            </ReactFlow>
          )}

          {def && (
            <div className="palette">
              <span className="palette__label">Add</span>
              <button onClick={() => addNode('action')} disabled={readOnly}>action</button>
              <button onClick={() => addNode('condition')} disabled={readOnly}>condition</button>
              <button onClick={() => addNode('delay')} disabled={readOnly}>delay</button>
            </div>
          )}
        </main>

        <aside className="inspector">
          {selectedNode && (
            <NodeInspector
              node={selectedNode}
              activities={activities}
              readOnly={readOnly}
              onChange={(patch) => updateNode(selectedNode.id, patch)}
              onDelete={deleteSelected}
            />
          )}
          {selectedEdge && (
            <div className="panel">
              <div className="panel__title">Transition</div>
              <label className="field">
                <span>condition</span>
                <input
                  value={selectedEdge.data?.condition || ''}
                  placeholder="status == approved"
                  disabled={readOnly}
                  onChange={(e) => updateEdge(selectedEdge.id, e.target.value)}
                />
              </label>
              <p className="hint">
                Empty means the edge is always taken. Evaluated in declaration order, first match
                wins.
              </p>
              <button className="danger" onClick={deleteSelected} disabled={readOnly}>Delete edge</button>
            </div>
          )}
          {!selectedNode && !selectedEdge && (
            <div className="panel">
              <div className="panel__title">Graph</div>
              <p className="hint">
                Select a node or an edge to edit it. Drag from a node&apos;s right handle to connect
                steps.
              </p>
            </div>
          )}

          <div className="panel">
            <div className="panel__title">
              Validation
              {problems.length === 0 && def && <span className="badge badge--ok">valid</span>}
              {problems.length > 0 && <span className="badge badge--bad">{problems.length}</span>}
            </div>
            {problems.length === 0 && <p className="hint">No problems found.</p>}
            {problems.length > 0 && (
              <ul className="problems">
                {problems.map((p) => (
                  <li key={p}>{p}</li>
                ))}
              </ul>
            )}
          </div>

          {def && (
            <div className="panel">
              <div className="panel__title">Runs</div>
              {runs.length === 0 && <p className="hint">No runs yet.</p>}
              <ul className="runs">
                {runs.slice(0, 8).map((run) => (
                  <li key={run.run_id}>
                    <button
                      className={`run${activeRun?.run_id === run.run_id ? ' is-active' : ''}`}
                      onClick={() => inspectRun(run.run_id)}
                    >
                      <span className={`dot dot--${run.status}`} />
                      <span className="run__id">{run.run_id.slice(-10)}</span>
                      <span className="run__status">{run.status}</span>
                    </button>
                  </li>
                ))}
              </ul>
            </div>
          )}
        </aside>
      </div>

      {runForm.open && (
        <div className="drawer">
          <div className="drawer__head">
            <strong>Start a run</strong>
            <button className="ghost" onClick={() => setRunForm((f) => ({ ...f, open: false }))}>close</button>
          </div>
          <label className="field">
            <span>input (JSON)</span>
            <textarea
              rows={5}
              value={runForm.input}
              onChange={(e) => setRunForm((f) => ({ ...f, input: e.target.value }))}
            />
          </label>
          <div className="row">
            <label className="field field--inline">
              <span>mode</span>
              <select
                value={runForm.execute}
                onChange={(e) => setRunForm((f) => ({ ...f, execute: e.target.value }))}
              >
                <option value="inline">inline — execute now</option>
                <option value="async">async — leave to a worker</option>
              </select>
            </label>
            <button className="primary" onClick={startRun} disabled={busy}>Start run</button>
          </div>
        </div>
      )}

      {activeRun && (
        <section className="journal">
          <div className="journal__head">
            <strong>{activeRun.run_id}</strong>
            <span className={`pill pill--${activeRun.status}`}>{activeRun.status}</span>
            {activeRun.error && <span className="journal__error">{activeRun.error}</span>}
            <span className="spacer" />
            <button className="ghost" onClick={cancelRun} disabled={activeRun.status !== 'pending' && activeRun.status !== 'running' && activeRun.status !== 'compensating'}>
              cancel
            </button>
            <button className="ghost" onClick={resumeRun}>resume</button>
          </div>
          <table className="steps">
            <thead>
              <tr>
                <th>node</th>
                <th>try</th>
                <th>status</th>
                <th>detail</th>
              </tr>
            </thead>
            <tbody>
              {steps.map((step, i) => (
                <tr key={`${step.node_id}-${step.attempt}-${i}`}>
                  <td><code>{step.node_id}</code></td>
                  <td>{step.attempt}</td>
                  <td><span className={`dot dot--${step.status}`} />{step.status}</td>
                  <td className="detail">
                    {step.error || (step.output ? JSON.stringify(step.output) : '—')}
                  </td>
                </tr>
              ))}
              {steps.length === 0 && (
                <tr><td colSpan={4} className="hint">journal is empty</td></tr>
              )}
            </tbody>
          </table>
        </section>
      )}
    </div>
  )
}

function NodeInspector({ node, activities, readOnly, onChange, onDelete }) {
  const data = node.data
  return (
    <div className="panel">
      <div className="panel__title">Step</div>
      <label className="field">
        <span>id</span>
        <input value={node.id} disabled />
      </label>
      <label className="field">
        <span>name</span>
        <input
          value={data.name || ''}
          disabled={readOnly}
          onChange={(e) => onChange({ name: e.target.value })}
        />
      </label>
      <label className="field">
        <span>type</span>
        <select
          value={data.type}
          disabled={readOnly || data.type === 'trigger'}
          onChange={(e) => onChange({ type: e.target.value })}
        >
          <option value="trigger">trigger</option>
          <option value="action">action</option>
          <option value="condition">condition</option>
          <option value="delay">delay</option>
        </select>
      </label>

      {data.type === 'action' && (
        <>
          <label className="field">
            <span>activity</span>
            <select
              value={data.activity || ''}
              disabled={readOnly}
              onChange={(e) => onChange({ activity: e.target.value })}
            >
              <option value="">— select —</option>
              {activities.map((a) => (
                <option key={a} value={a}>{a}</option>
              ))}
            </select>
          </label>
          <label className="field">
            <span>compensate with</span>
            <select
              value={data.compensate || ''}
              disabled={readOnly}
              onChange={(e) => onChange({ compensate: e.target.value })}
            >
              <option value="">— irreversible —</option>
              {activities.map((a) => (
                <option key={a} value={a}>{a}</option>
              ))}
            </select>
          </label>
          <p className="hint">
            A step without compensation is irreversible, and the validator will refuse to place one
            before a step that can be undone.
          </p>
        </>
      )}

      {data.type === 'delay' && (
        <label className="field">
          <span>duration (ms)</span>
          <input
            type="number"
            min="1"
            value={Math.round((data.duration || 0) / 1e6)}
            disabled={readOnly}
            onChange={(e) => onChange({ duration: Number(e.target.value) * 1e6 })}
          />
        </label>
      )}

      {data.type === 'action' && (
        <label className="field">
          <span>config (JSON)</span>
          <textarea
            rows={8}
            className="mono"
            placeholder={'{\n  "source": "@buyer",\n  "destination": "@seller"\n}'}
            value={data.configText || ''}
            disabled={readOnly}
            onChange={(e) => onChange({ configText: e.target.value })}
          />
        </label>
      )}

      <div className="row">
        <label className="field field--inline">
          <span>max attempts</span>
          <input
            type="number"
            min="0"
            value={data.retry?.max_attempts || 0}
            disabled={readOnly}
            onChange={(e) =>
              onChange({ retry: { ...(data.retry || {}), max_attempts: Number(e.target.value) } })
            }
          />
        </label>
        <label className="field field--inline">
          <span>backoff (ms)</span>
          <input
            type="number"
            min="0"
            value={Math.round((data.retry?.backoff || 0) / 1e6)}
            disabled={readOnly}
            onChange={(e) =>
              onChange({ retry: { ...(data.retry || {}), backoff: Number(e.target.value) * 1e6 } })
            }
          />
        </label>
      </div>

      {data.type === 'delay' && <p className="hint">Current wait: {formatDuration(data.duration)}</p>}

      <button className="danger" onClick={onDelete} disabled={readOnly || data.type === 'trigger'}>
        Delete step
      </button>
    </div>
  )
}

function KeyGate({ onSubmit }) {
  const [value, setValue] = useState('')
  return (
    <div className="gate">
      <div className="gate__card">
        <h1>Tract Studio</h1>
        <p>
          The API is running with authentication enabled. Paste the master key
          (<code>server.secret_key</code>) or an API key with the <code>workflows</code> scope.
        </p>
        <label className="field">
          <span>X-Tract-Key</span>
          <input
            type="password"
            value={value}
            autoFocus
            onChange={(e) => setValue(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter' && value) {
                setApiKey(value)
                onSubmit()
              }
            }}
          />
        </label>
        <button
          className="primary"
          disabled={!value}
          onClick={() => {
            setApiKey(value)
            onSubmit()
          }}
        >
          Connect
        </button>
        <p className="hint">The key is stored in this browser only.</p>
      </div>
    </div>
  )
}
