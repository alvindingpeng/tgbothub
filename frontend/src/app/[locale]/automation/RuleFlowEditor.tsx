'use client';

import { useEffect, useMemo, useRef, useState } from 'react';
import {
  ReactFlow,
  Background,
  Controls,
  useNodesState,
  useEdgesState,
  Handle,
  Position,
  type Node,
  type Edge,
  type NodeProps,
  type NodeTypes,
} from '@xyflow/react';
import '@xyflow/react/dist/style.css';
import { Plus, Trash2, MousePointerClick, GitBranch, Copy, Undo2, Redo2, LayoutGrid } from 'lucide-react';
import ActionListEditor, {
  newAction as makeAction,
  countActions,
  type Action,
  type ActionEditorCtx,
} from './ActionListEditor';

interface Condition {
  field: string;
  operator: string;
  value: string;
  negate?: boolean;
}

interface FlowNodeData extends Record<string, unknown> {
  kind: 'trigger' | 'conditions' | 'action' | 'branch' | 'then' | 'else';
  title: string;
  subtitle: string;
  /** 点击子节点时 inspector 应聚焦的顶层动作索引 */
  focus: string;
}

interface RuleFlowEditorProps {
  focusNodeId?: string;
  triggerType: string;
  onTriggerTypeChange: (t: string) => void;
  conditions: Condition[];
  actions: Action[];
  onActionsChange: (next: Action[]) => void;
  actionCtx: ActionEditorCtx;
  FIELDS: { value: string; label: string }[];
  OPERATORS: { value: string; label: string; needsValue: boolean }[];
  updateCondition: (idx: number, patch: Partial<Condition>) => void;
  addCondition: () => void;
  removeCondition: (idx: number) => void;
  tr: (k: string) => string;
  locale: string;
}

const KIND_COLOR: Record<string, string> = {
  trigger: '#6366f1',
  conditions: '#f59e0b',
  action: '#10b981',
  branch: '#8b5cf6',
  then: '#22c55e',
  else: '#94a3b8',
};

function FlowNode({ data, selected }: NodeProps) {
  const d = data as FlowNodeData;
  const color = KIND_COLOR[d.kind] || '#64748b';
  const isSub = d.kind === 'then' || d.kind === 'else';
  return (
    <div
      className="rounded-lg border bg-card shadow-sm"
      style={{
        borderColor: selected ? color : '#e2e8f0',
        borderLeftWidth: 4,
        borderLeftColor: color,
        minWidth: isSub ? 150 : 180,
        opacity: isSub ? 0.94 : 1,
      }}
    >
      <Handle type="target" position={Position.Left} style={{ background: color }} />
      <div className={isSub ? 'px-2.5 py-1.5' : 'px-3 py-2'}>
        <div className="text-[10px] uppercase tracking-wide flex items-center gap-1" style={{ color }}>
          {d.kind === 'branch' && <GitBranch className="w-3 h-3" />}
          {d.kind}
        </div>
        <div className={`font-semibold text-text-primary leading-snug ${isSub ? 'text-[11px]' : 'text-xs'}`}>{d.title}</div>
        <div className="text-[11px] text-text-muted mt-0.5 line-clamp-2">{d.subtitle}</div>
      </div>
      <Handle type="source" position={Position.Right} style={{ background: color }} />
    </div>
  );
}

const nodeTypes: NodeTypes = { flow: FlowNode };

const TRIGGER_KEYS = [
  'message',
  'member_join',
  'member_leave',
  'scheduled',
  'callback_query',
  'edited_message',
  'poll',
] as const;

export default function RuleFlowEditor(props: RuleFlowEditorProps) {
  const {
    triggerType, onTriggerTypeChange, conditions, actions, onActionsChange, actionCtx,
    FIELDS, OPERATORS,
    updateCondition, addCondition, removeCondition,
    tr,
  } = props;

  const ACTIONS = actionCtx.ACTIONS;
  const [selectedNodeId, setSelectedNodeId] = useState<string>('trigger');
	useEffect(() => { if (props.focusNodeId) setSelectedNodeId(props.focusNodeId); }, [props.focusNodeId]);
	const [selectedActionIndexes,setSelectedActionIndexes]=useState<number[]>([]);
	const undoRef=useRef<Action[][]>([]),redoRef=useRef<Action[][]>([]);
	const applyActions=(next:Action[],remember=true)=>{if(remember){undoRef.current.push(structuredClone(actions));if(undoRef.current.length>50)undoRef.current.shift();redoRef.current=[]}onActionsChange(next)};
	const undo=()=>{const prev=undoRef.current.pop();if(!prev)return;redoRef.current.push(structuredClone(actions));onActionsChange(prev)};
	const redo=()=>{const next=redoRef.current.pop();if(!next)return;undoRef.current.push(structuredClone(actions));onActionsChange(next)};
	const copySelected=()=>{const picked=selectedActionIndexes.sort((a,b)=>a-b).map(i=>structuredClone(actions[i])).filter(Boolean);if(picked.length)applyActions([...actions,...picked])};

  const triggerLabel = (() => {
    const m: Record<string, string> = {
      message: tr('trig.message'), member_join: tr('trig.memberJoin'), member_leave: tr('trig.memberLeave'),
      scheduled: tr('trig.scheduled'), callback_query: tr('trig.callbackQuery'), edited_message: tr('trig.editedMessage'), poll: tr('trig.poll'),
    };
    return m[triggerType] || triggerType;
  })();

  const actionSummary = (a: Action): string => {
    const meta = ACTIONS.find((x) => x.value === a.type);
    const label = meta?.label || a.type;
    const cfg = a.config || {};
    const extras: string[] = [];
    if (a.type === 'branch' && a.branch) {
      const c = a.branch.if;
      const keyLabel = c.source === 'var' ? `$${c.key}` : FIELDS.find((f) => f.value === c.key)?.label || c.key;
      const op = OPERATORS.find((o) => o.value === c.operator)?.label || c.operator;
      extras.push(`${c.negate ? '¬ ' : ''}${keyLabel} ${op}${c.value ? ` "${c.value}"` : ''}`);
    }
    if (a.type === 'reply' || a.type === 'send_to_chat') extras.push(String(cfg.text || '').slice(0, 30));
    if (a.type === 'call_api') extras.push(`${String(cfg.method || 'GET')} ${String(cfg.url || '').slice(0, 24)}`);
    if (a.type === 'warn') extras.push(String(cfg.reason || '').slice(0, 20));
    if (a.type === 'forward') extras.push(String(cfg.target_chat || '').slice(0, 20));
    if (a.on_error === 'stop') extras.push(tr('m3.onErrorStopBadge'));
    return [label, ...extras].filter(Boolean).join(' · ');
  };

  const conditionSummary = (c: Condition): string => {
    const f = FIELDS.find((x) => x.value === c.field)?.label || c.field;
    const o = OPERATORS.find((x) => x.value === c.operator)?.label || c.operator;
    const v = OPERATORS.find((x) => x.value === c.operator)?.needsValue ? ` "${c.value}"` : '';
    return `${c.negate ? '¬ ' : ''}${f} ${o}${v}`;
  };

  const sig = useMemo(
    () => JSON.stringify({
      t: triggerType,
      c: conditions.map((c) => [c.field, c.operator, c.value, c.negate]),
      a: actions,
    }),
    [triggerType, conditions, actions],
  );

  /**
   * 布局：顶层动作纵向串联在 x=620；branch 的 then/else 子动作缩进到 x=880，
   * 只读展示（点击后 inspector 聚焦到父分支的递归编辑器），避免画布陷入无限嵌套。
   */
  const buildGraph = (): { nodes: Node<FlowNodeData>[]; edges: Edge[] } => {
    const ns: Node<FlowNodeData>[] = [
      {
        id: 'trigger', type: 'flow', position: { x: 0, y: 140 },
        data: { kind: 'trigger', title: triggerLabel, subtitle: tr('vf.triggerNodeHint'), focus: 'trigger' },
      },
      {
        id: 'conditions', type: 'flow', position: { x: 300, y: 140 },
        data: {
          kind: 'conditions',
          title: tr('vf.conditions'),
          subtitle: conditions.length ? `${conditions.length} ${tr('vf.items')} · ${conditions.map(conditionSummary).join('; ')}` : tr('vf.none'),
          focus: 'conditions',
        },
      },
    ];
    const es: Edge[] = [{ id: 'e-t-c', source: 'trigger', target: 'conditions' }];

    let row = 0;
    actions.forEach((a, i) => {
      const isBranch = a.type === 'branch';
      const id = `action-${i}`;
      ns.push({
        id, type: 'flow', position: { x: 620, y: row * 104 },
        data: {
          kind: isBranch ? 'branch' : 'action',
          title: `#${i + 1} ${ACTIONS.find((x) => x.value === a.type)?.label || a.type}`,
          subtitle: actionSummary(a),
          focus: id,
        },
      });
      row++;
      es.push(i === 0
        ? { id: 'e-c-a0', source: 'conditions', target: 'action-0' }
        : { id: `e-a${i - 1}-a${i}`, source: `action-${i - 1}`, target: id });

      if (isBranch && a.branch) {
        (['then', 'else'] as const).forEach((leg) => {
          const list = (leg === 'then' ? a.branch?.then : a.branch?.else) || [];
          list.forEach((sa, j) => {
            const sid = `sub-${i}-${leg}-${j}`;
            const nested = sa.type === 'branch' ? ` (+${countActions([sa]) - 1})` : '';
            ns.push({
              id: sid, type: 'flow', position: { x: 880, y: row * 104 },
              data: {
                kind: leg,
                title: `${leg === 'then' ? tr('m4.thenLabel') : tr('m4.elseLabel')} #${j + 1}${nested}`,
                subtitle: actionSummary(sa),
                focus: id,
              },
            });
            row++;
            es.push({
              id: `e-${sid}`,
              source: j === 0 ? id : `sub-${i}-${leg}-${j - 1}`,
              target: sid,
              animated: leg === 'then',
              style: { stroke: KIND_COLOR[leg] },
            });
          });
        });
      }
    });
    return { nodes: ns, edges: es };
  };

  const initial = buildGraph();
  const [nodes, setNodes, onNodesChange] = useNodesState<Node<FlowNodeData>>(initial.nodes);
  const [edges, setEdges, onEdgesChange] = useEdgesState<Edge>(initial.edges);
  const nodesRef = useRef(nodes);
  nodesRef.current = nodes;

  useEffect(() => {
    const g = buildGraph();
    setNodes(g.nodes);
    setEdges(g.edges);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [sig]);

  const moveTopAction = (from: number, to: number) => {
    if (to < 0 || to >= actions.length || from === to) return;
    const next = [...actions];
    const [item] = next.splice(from, 1);
    next.splice(to, 0, item);
	applyActions(next);
  };

  const onNodeDragStop = (_: unknown, node: Node) => {
    if (!/^action-\d+$/.test(node.id)) return;
    const from = Number(node.id.split('-')[1]);
    const ordered = [...nodesRef.current]
      .filter((n) => /^action-\d+$/.test(n.id))
      .sort((a, b) => a.position.y - b.position.y);
    const to = ordered.findIndex((n) => n.id === node.id);
    if (to !== -1 && to !== from) moveTopAction(from, to);
  };

  // ---------- Inspector ----------
  const renderInspector = () => {
    if (selectedNodeId === 'trigger') {
      return (
        <div className="space-y-3">
          <div className="text-xs font-semibold text-text-secondary uppercase tracking-wide">{tr('vf.trigger')}</div>
          <div>
            <label className="block text-[11px] font-medium mb-1">{tr('vf.selectTrigger')}</label>
            <select
              value={triggerType}
              onChange={(e) => onTriggerTypeChange(e.target.value)}
              className="w-full px-2 py-1.5 rounded border border-border bg-card text-xs focus:outline-none focus:border-accent"
            >
              {TRIGGER_KEYS.map((t) => (
                <option key={t} value={t}>
                  {t === 'message' ? tr('trig.message') : t === 'member_join' ? tr('trig.memberJoin') : t === 'member_leave' ? tr('trig.memberLeave') : t === 'scheduled' ? tr('trig.scheduled') : t === 'callback_query' ? tr('trig.callbackQuery') : t === 'edited_message' ? tr('trig.editedMessage') : tr('trig.poll')}
                </option>
              ))}
            </select>
          </div>
          <p className="text-[11px] text-text-muted">{tr('vf.triggerHint')}</p>
        </div>
      );
    }

    if (selectedNodeId === 'conditions') {
      return (
        <div className="space-y-3">
          <div className="flex items-center justify-between">
            <div className="text-xs font-semibold text-text-secondary uppercase tracking-wide">{tr('vf.conditions')}</div>
            <button onClick={addCondition} className="text-[11px] px-2 py-1 rounded bg-tertiary text-accent hover:bg-accent/10 flex items-center gap-1">
              <Plus className="w-3 h-3" />{tr('vf.addCondition')}
            </button>
          </div>
          {conditions.length === 0 ? (
            <p className="text-[11px] text-text-muted">{tr('vf.none')}</p>
          ) : (
            <div className="space-y-2">
              {conditions.map((c, idx) => (
                <div key={idx} className="bg-tertiary rounded-lg p-2 space-y-1.5">
                  <div className="flex items-center gap-1">
                    <select
                      value={c.field}
                      onChange={(e) => updateCondition(idx, { field: e.target.value })}
                      className="flex-1 px-1.5 py-1 rounded border border-border bg-card text-[11px]"
                    >
                      {FIELDS.map((f) => (<option key={f.value} value={f.value}>{f.label}</option>))}
                    </select>
                    <button onClick={() => removeCondition(idx)} className="p-1 rounded hover:bg-danger/10 text-text-muted hover:text-danger" title={tr('vf.delete')}>
                      <Trash2 className="w-3.5 h-3.5" />
                    </button>
                  </div>
                  <select
                    value={c.operator}
                    onChange={(e) => {
                      const op = OPERATORS.find((o) => o.value === e.target.value);
                      updateCondition(idx, { operator: e.target.value, value: op?.needsValue ? c.value : '' });
                    }}
                    className="w-full px-1.5 py-1 rounded border border-border bg-card text-[11px]"
                  >
                    {OPERATORS.map((o) => (<option key={o.value} value={o.value}>{o.label}</option>))}
                  </select>
                  {OPERATORS.find((o) => o.value === c.operator)?.needsValue && (
                    <input
                      type="text"
                      value={c.value}
                      onChange={(e) => updateCondition(idx, { value: e.target.value })}
                      className="w-full px-1.5 py-1 rounded border border-border bg-card text-[11px]"
                      placeholder={tr('vf.compareValue')}
                    />
                  )}
                  <label className="flex items-center gap-1 text-[11px] text-text-muted cursor-pointer">
                    <input type="checkbox" checked={!!c.negate} onChange={(e) => updateCondition(idx, { negate: e.target.checked })} />
                    {tr('vf.negate')}
                  </label>
                </div>
              ))}
            </div>
          )}
        </div>
      );
    }

    const m = /^action-(\d+)$/.exec(selectedNodeId);
    if (m) {
      const idx = Number(m[1]);
      const a = actions[idx];
      if (!a) return null;
      return (
        <div className="space-y-3">
          <div className="text-xs font-semibold text-text-secondary uppercase tracking-wide">
            {`#${idx + 1} ${tr('vf.actions')}`}
          </div>
          {/* 复用与表单模式完全相同的递归编辑器：分支的 Then/Else 在此就地编辑 */}
          <ActionListEditor
            ctx={actionCtx}
            actions={[a]}
            onChange={(next) => {
              const merged = [...actions];
              merged.splice(idx, 1, ...next);
			  applyActions(merged);
            }}
          />
        </div>
      );
    }

    return (
      <div className="flex flex-col items-center justify-center h-full text-center text-text-muted">
        <MousePointerClick className="w-8 h-8 mb-2 opacity-40" />
        <p className="text-[11px]">{tr('vf.emptyHint')}</p>
      </div>
    );
  };

  return (
    <div className="flex flex-col gap-2">
      <div className="flex items-center justify-between text-[11px] text-text-muted">
        <div className="flex items-center gap-2">
          <MousePointerClick className="w-3.5 h-3.5" />
          <span>{tr('vf.dragHint')}</span>
        </div>
        <div className="flex items-center gap-2">
          <span>{tr('m4.totalLabel')}: {countActions(actions)}</span>
          <button
            type="button"
			onClick={() => applyActions([...actions, makeAction(actionCtx)])}
            className="px-2 py-1 rounded bg-tertiary text-accent hover:bg-accent/10 flex items-center gap-1"
          >
            <Plus className="w-3 h-3" />{tr('formAddAction')}
          </button>
          <button
            type="button"
			onClick={() => applyActions([...actions, makeAction(actionCtx, 'branch')])}
            className="px-2 py-1 rounded bg-accent/10 text-accent hover:bg-accent/20 flex items-center gap-1"
          >
            <GitBranch className="w-3 h-3" />{tr('m4.addBranch')}
          </button>
		  <button type="button" onClick={copySelected} disabled={!selectedActionIndexes.length} aria-label="复制选中节点" className="p-1 disabled:opacity-40"><Copy className="h-3.5 w-3.5"/></button>
		  <button type="button" onClick={undo} disabled={!undoRef.current.length} aria-label="撤销" className="p-1 disabled:opacity-40"><Undo2 className="h-3.5 w-3.5"/></button>
		  <button type="button" onClick={redo} disabled={!redoRef.current.length} aria-label="重做" className="p-1 disabled:opacity-40"><Redo2 className="h-3.5 w-3.5"/></button>
		  <button type="button" onClick={()=>{const g=buildGraph();setNodes(g.nodes);setEdges(g.edges)}} aria-label="自动布局" className="p-1"><LayoutGrid className="h-3.5 w-3.5"/></button>
        </div>
      </div>
      <div className="flex gap-3" style={{ height: 520 }}>
        <div className="flex-1 border border-border rounded-lg overflow-hidden bg-tertiary/30">
          <ReactFlow
            nodes={nodes}
            edges={edges}
            onNodesChange={onNodesChange}
            onEdgesChange={onEdgesChange}
            onNodeClick={(_, n) => setSelectedNodeId(((n.data as FlowNodeData)?.focus as string) || n.id)}
            onNodeDragStop={onNodeDragStop}
			onSelectionChange={({nodes:selected})=>setSelectedActionIndexes(selected.map(n=>/^action-(\d+)$/.exec(n.id)).filter(Boolean).map(m=>Number(m![1])))}
			selectionOnDrag
			multiSelectionKeyCode={["Control","Meta","Shift"]}
            nodeTypes={nodeTypes}
            fitView
            proOptions={{ hideAttribution: true }}
          >
            <Background />
            <Controls />
          </ReactFlow>
        </div>
        <div className="w-80 border border-border rounded-lg p-3 overflow-y-auto bg-card">
          {renderInspector()}
        </div>
      </div>
    </div>
  );
}
