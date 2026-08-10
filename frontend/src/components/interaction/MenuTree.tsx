'use client';

import { useMemo, useState, type CSSProperties, type KeyboardEvent } from 'react';
import {
  DndContext,
  DragOverlay,
  PointerSensor,
  KeyboardSensor,
  useSensor,
  useSensors,
  closestCenter,
  type DragStartEvent,
  type DragMoveEvent,
  type DragEndEvent,
} from '@dnd-kit/core';
import {
  SortableContext,
  useSortable,
  verticalListSortingStrategy,
  sortableKeyboardCoordinates,
  arrayMove,
} from '@dnd-kit/sortable';
import { CSS } from '@dnd-kit/utilities';
import { Plus, Trash2, GripVertical } from 'lucide-react';
import type { InteractionMenu } from '@/lib/types';
import type { FlatMenu } from '@/lib/interactionModel';
import { flattenMenus, unflattenMenus, removeWithDescendants, siblingsOf, defaultMenu, genId } from '@/lib/interactionModel';

const INDENT = 24; // 每级缩进；设计稿：水平位移 ≥24px 视为改层级
const MAX_DEPTH = 5; // 设计稿：菜单树 5 级深度上限

interface Props {
  menus: InteractionMenu[];
  selectedId: string | null;
  onSelect: (id: string | null) => void;
  onChange: (menus: InteractionMenu[]) => void;
  tr: (k: string) => string;
}

/** 由扁平列表 + 拖拽位移推算目标层级与父节点（dnd-kit 官方 Sortable Tree 范式） */
function getProjection(
  items: FlatMenu[],
  activeId: string,
  overId: string,
  dragOffsetX: number,
): { depth: number; parentId: string | null } {
  const overIndex = items.findIndex((i) => i.id === overId);
  const activeIndex = items.findIndex((i) => i.id === activeId);
  const activeItem = items[activeIndex];
  const newItems = arrayMove(items, activeIndex, overIndex);
  const previousItem = newItems[overIndex - 1];
  const dragDepth = Math.round(dragOffsetX / INDENT);
  const projectedDepth = activeItem.depth + dragDepth;
  const minDepth = previousItem
    ? previousItem.depth + (previousItem.parentId === activeItem.parentId ? 0 : 1)
    : 0;
  let depth = projectedDepth;
  if (depth > MAX_DEPTH) depth = MAX_DEPTH;
  if (depth < minDepth) depth = minDepth;

  let parentId: string | null = null;
  if (depth === 0) {
    parentId = null;
  } else if (depth === previousItem?.depth) {
    parentId = previousItem.parentId;
  } else if (depth > previousItem?.depth) {
    parentId = previousItem.id;
  } else {
    let i = overIndex - 1;
    while (i >= 0 && newItems[i].depth >= depth) i--;
    parentId = newItems[i] ? newItems[i].parentId : null;
  }
  return { depth, parentId };
}

export default function MenuTree({ menus, selectedId, onSelect, onChange, tr }: Props) {
  const flat = useMemo(() => flattenMenus(menus), [menus]);
  const [activeId, setActiveId] = useState<string | null>(null);
  const [proj, setProj] = useState<{ id: string; depth: number; parentId: string | null } | null>(null);
  const [announce, setAnnounce] = useState('');

  const sensors = useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 4 } }),
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
  );

  const addRoot = () => {
    const id = genId();
    const order = menus.filter((m) => m.parent_id === null).length;
    onChange([...menus, defaultMenu(id, null, order)]);
    onSelect(id);
  };

  const addChild = (parentId: string) => {
    const id = genId();
    const order = menus.filter((m) => m.parent_id === parentId).length;
    onChange([...menus, defaultMenu(id, parentId, order)]);
    onSelect(id);
  };

  const remove = (id: string) => {
    const next = removeWithDescendants(menus, id);
    onChange(next);
    if (selectedId === id) onSelect(null);
  };

  // ---- 键盘重排 / 改层级（Alt+方向键，dnd-kit 之外的无障碍替代） ----
  const moveUp = (id: string) => {
    const m = menus.find((x) => x.id === id);
    if (!m) return;
    const sibs = siblingsOf(menus, m.parent_id);
    const idx = sibs.findIndex((x) => x.id === id);
    if (idx <= 0) return;
    const a = sibs[idx - 1];
    const b = sibs[idx];
    onChange(menus.map((x) => (x.id === a.id ? { ...a, order: b.order } : x.id === b.id ? { ...b, order: a.order } : x)));
    setAnnounce(tr('movedTo'));
  };
  const moveDown = (id: string) => {
    const m = menus.find((x) => x.id === id);
    if (!m) return;
    const sibs = siblingsOf(menus, m.parent_id);
    const idx = sibs.findIndex((x) => x.id === id);
    if (idx < 0 || idx >= sibs.length - 1) return;
    const a = sibs[idx];
    const b = sibs[idx + 1];
    onChange(menus.map((x) => (x.id === a.id ? { ...a, order: b.order } : x.id === b.id ? { ...b, order: a.order } : x)));
    setAnnounce(tr('movedTo'));
  };
  const indent = (id: string) => {
    const m = menus.find((x) => x.id === id);
    if (!m) return;
    const sibs = siblingsOf(menus, m.parent_id);
    const idx = sibs.findIndex((x) => x.id === id);
    if (idx <= 0) return;
    const newParent = sibs[idx - 1];
    const order = menus.filter((x) => x.parent_id === newParent.id).length;
    onChange(menus.map((x) => (x.id === id ? { ...x, parent_id: newParent.id, order } : x)));
    setAnnounce(tr('reparented'));
  };
  const outdent = (id: string) => {
    const m = menus.find((x) => x.id === id);
    if (!m || !m.parent_id) return;
    const parent = menus.find((x) => x.id === m.parent_id);
    if (!parent) return;
    const order = parent.order + 1;
    onChange(menus.map((x) => (x.id === id ? { ...x, parent_id: parent.parent_id, order } : x)));
    setAnnounce(tr('promoted'));
  };

  const onDragStart = (e: DragStartEvent) => setActiveId(String(e.active.id));
  const onDragMove = (e: DragMoveEvent) => {
    const { active, over } = e;
    if (!over) {
      setProj(null);
      return;
    }
    const p = getProjection(flat, String(active.id), String(over.id), e.delta.x);
    setProj({ id: String(active.id), depth: p.depth, parentId: p.parentId });
  };
  const onDragEnd = (e: DragEndEvent) => {
    const { active, over } = e;
    setActiveId(null);
    setProj(null);
    if (!over) return;
    const p = getProjection(flat, String(active.id), String(over.id), e.delta.x);
    const overIndex = flat.findIndex((i) => i.id === over.id);
    const activeIndex = flat.findIndex((i) => i.id === active.id);
    const newItems = arrayMove(flat, activeIndex, overIndex);
    newItems[overIndex] = { ...newItems[overIndex], depth: p.depth, parentId: p.parentId };
    onChange(unflattenMenus(newItems));
    setAnnounce(p.parentId ? tr('reparented') : tr('promoted'));
  };

  const activeNode = flat.find((f) => f.id === activeId)?.node ?? null;

  return (
    <div className="flex h-full flex-col">
      <div className="mb-2 flex items-center justify-between">
        <span className="text-[11px] font-medium uppercase tracking-wide text-zinc-400">{tr('menus')}</span>
        <button
          type="button"
          onClick={addRoot}
          aria-label={tr('addMenu')}
          className="inline-flex items-center gap-1 rounded border border-zinc-200 px-2 py-1 text-xs text-zinc-700 hover:bg-zinc-50 dark:border-zinc-700 dark:text-zinc-200 dark:hover:bg-zinc-800"
        >
          <Plus className="h-3.5 w-3.5" />
          {tr('addMenu')}
        </button>
      </div>

      <div className="min-h-0 flex-1 overflow-auto">
        <DndContext
          sensors={sensors}
          collisionDetection={closestCenter}
          onDragStart={onDragStart}
          onDragMove={onDragMove}
          onDragEnd={onDragEnd}
        >
          <SortableContext items={flat.map((f) => f.id)} strategy={verticalListSortingStrategy}>
            {flat.length === 0 && (
              <div className="px-1 py-3 text-xs text-zinc-400">{tr('menuTreeEmpty')}</div>
            )}
            {flat.map((f) => (
              <TreeItem
                key={f.id}
                item={f}
                selected={f.id === selectedId}
                projected={proj?.id === f.id ? proj : null}
                onSelect={onSelect}
                onAddChild={addChild}
                onRemove={remove}
                onKeyMove={{ up: moveUp, down: moveDown, indent, outdent }}
                tr={tr}
              />
            ))}
          </SortableContext>
          <DragOverlay>
            {activeNode ? (
              <div className="rounded border border-indigo-300 bg-white px-2 py-1 text-xs shadow dark:bg-zinc-800">
                {activeNode.title || activeNode.title_en || tr('unnamed')}
              </div>
            ) : null}
          </DragOverlay>
        </DndContext>
      </div>

      <div aria-live="assertive" className="sr-only">
        {announce}
      </div>
    </div>
  );
}

interface ItemProps {
  item: FlatMenu;
  selected: boolean;
  projected: { depth: number; parentId: string | null } | null;
  onSelect: (id: string) => void;
  onAddChild: (id: string) => void;
  onRemove: (id: string) => void;
  onKeyMove: {
    up: (id: string) => void;
    down: (id: string) => void;
    indent: (id: string) => void;
    outdent: (id: string) => void;
  };
  tr: (k: string) => string;
}

function TreeItem({ item, selected, projected, onSelect, onAddChild, onRemove, onKeyMove, tr }: ItemProps) {
  const { attributes, listeners, setNodeRef, transform, transition, isDragging } = useSortable({ id: item.id });
  const depth = projected ? projected.depth : item.depth;

  const style: CSSProperties = {
    transform: CSS.Translate.toString(transform),
    transition,
    marginLeft: depth * INDENT,
    opacity: isDragging ? 0.4 : 1,
  };

  const label = item.node.title || item.node.title_en || tr('unnamed');

  const onKeyDown = (e: KeyboardEvent) => {
    if (!e.altKey) return;
    if (e.key === 'ArrowUp') {
      e.preventDefault();
      onKeyMove.up(item.id);
    } else if (e.key === 'ArrowDown') {
      e.preventDefault();
      onKeyMove.down(item.id);
    } else if (e.key === 'ArrowRight') {
      e.preventDefault();
      onKeyMove.indent(item.id);
    } else if (e.key === 'ArrowLeft') {
      e.preventDefault();
      onKeyMove.outdent(item.id);
    }
  };

  return (
    <div
      ref={setNodeRef}
      style={style}
      onClick={() => onSelect(item.id)}
      onKeyDown={onKeyDown}
      className={`group flex items-center gap-1 rounded px-1 py-1 text-xs ${
        selected ? 'bg-indigo-50 dark:bg-indigo-950/40' : 'hover:bg-zinc-50 dark:hover:bg-zinc-800/60'
      } ${item.node.enabled ? 'text-zinc-700 dark:text-zinc-200' : 'text-zinc-400 line-through'}`}
    >
      <button
        type="button"
        aria-label={tr('moveHint')}
        className="cursor-grab touch-none text-zinc-300 hover:text-zinc-500 active:cursor-grabbing"
        {...attributes}
        {...listeners}
      >
        <GripVertical className="h-3.5 w-3.5" />
      </button>
      <span className="flex-1 truncate">{label}</span>
      <button
        type="button"
        onClick={(e) => {
          e.stopPropagation();
          onAddChild(item.id);
        }}
        aria-label={tr('addSubMenu')}
        className="rounded p-0.5 text-zinc-400 opacity-0 hover:bg-zinc-100 hover:text-indigo-500 group-hover:opacity-100 dark:hover:bg-zinc-700"
      >
        <Plus className="h-3 w-3" />
      </button>
      <button
        type="button"
        onClick={(e) => {
          e.stopPropagation();
          onRemove(item.id);
        }}
        aria-label={tr('deleteMenu')}
        className="rounded p-0.5 text-zinc-400 opacity-0 hover:bg-red-100 hover:text-red-500 group-hover:opacity-100 dark:hover:bg-red-950"
      >
        <Trash2 className="h-3 w-3" />
      </button>
    </div>
  );
}
