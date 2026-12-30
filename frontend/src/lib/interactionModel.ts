// 菜单/按钮模型的工厂与树操作工具，契约对齐后端 interaction.MenuNode / Button。
import type {
  InteractionMenu,
  InteractionButton,
  InteractionAction,
  InteractionCommand,
  CommandSetting,
} from './types';

const commandName = (name: string) => (name || '').trim().replace(/^\//, '').toLowerCase();

/** 生成短 ID（用于菜单节点 / 按钮） */
export function genId(prefix = 'm'): string {
  return `${prefix}_${Math.random().toString(36).slice(2, 9)}`;
}

/**
 * 把「旧命令管理」里的内置技能命令映射成 Studio 可视化命令。
 *
 * 关键点：`menu_only = true`。这类命令只在 Telegram 命令菜单层做覆盖（描述 / 可见性 /
 * 是否入菜单 / 排序），后端运行时不会用它接管执行，命令仍由原技能处理。
 * 用户把「仅菜单覆盖」关掉并配置动作链后，它才升级为完全自定义命令。
 */
export function commandFromBuiltin(item: CommandSetting, order: number): InteractionCommand {
  return {
    id: genId('c'),
    name: commandName(item.command_name),
    enabled: true,
    order,
    description: item.description || '',
    description_en: item.description_en || '',
    menu_only: true,
    scope: {
      visibility: item.admin_only ? 'admin' : 'all',
      whitelist_user_ids: [],
      chat_types: [],
      in_menu: item.in_menu,
      visible: item.visible !== false,
    },
    params: [],
    param_mode: 'positional',
    rate_limit: { enabled: false, per_user_seconds: 0, per_chat_seconds: 0, exceeded_text: '' },
    actions: [],
    reply_markup: null,
    skill_id: item.skill_id,
    skill_name: item.skill_name,
    skill_name_en: item.skill_name_en,
    skill_enabled: item.skill_enabled,
  };
}

/**
 * 合并内置命令到现有命令列表：只补齐「列表里还没有的名字」，绝不覆盖用户已有配置。
 * 返回新列表与新增数量，便于 UI 提示「已导入 N 条」。
 */
export function mergeBuiltinCommands(
  existing: InteractionCommand[],
  builtins: CommandSetting[],
): { commands: InteractionCommand[]; added: number } {
  const taken = new Set(existing.map((c) => commandName(c.name)));
  let order = existing.length;
  const appended: InteractionCommand[] = [];
  let changed = false;
  const synced = existing.map((command) => {
    const builtin = builtins.find((item) => commandName(item.command_name) === commandName(command.name));
    if (builtin && command.skill_id === builtin.skill_id && command.menu_only === undefined && (command.actions ?? []).length === 0) {
      changed = true;
      return { ...command, menu_only: true };
    }
    return command;
  });

  for (const item of builtins) {
    const name = commandName(item.command_name);
    if (!name || item.skill_enabled === false || taken.has(name)) continue;
    // 工作台只导入本群已启用且未被管理员下架的技能命令。
    taken.add(name);
    appended.push(commandFromBuiltin(item, order));
    order += 1;
  }

  if (appended.length === 0 && !changed) return { commands: existing, added: 0 };
  return { commands: [...synced, ...appended], added: appended.length };
}

/**
 * 用最新的内置命令列表刷新已有命令上的「技能元数据」（skill_id / skill_name / skill_enabled）。
 *
 * 只同步这些只读的技能信息，绝不触碰用户配置（enabled / scope / actions / 文案 / 参数等）。
 * 解决的问题：这些字段是导入那一刻写进配置里的快照，技能后来在本群被启用或停用后，
 * 工作台左侧列表的「技能未启用」徽标会一直停留在陈旧状态，和详情页对不上。
 *
 * 返回值在无变化时原样返回入参，避免引发无谓的 re-render。
 */
export function syncBuiltinMeta(
  existing: InteractionCommand[],
  builtins: CommandSetting[],
): InteractionCommand[] {
  if (existing.length === 0 || builtins.length === 0) return existing;

  const byName = new Map<string, CommandSetting>();
  for (const item of builtins) {
    const name = commandName(item.command_name);
    if (name && !byName.has(name)) byName.set(name, item);
  }

  let changed = false;
  const next = existing.map((c) => {
    const b = c.menu_only ? byName.get(commandName(c.name)) : undefined;

    // 纯自定义命令：没有对应的内置定义，清掉可能残留的技能标记，避免误报「技能未启用」
    if (!b) {
      if (c.skill_id === undefined && c.skill_enabled === undefined) return c;
      changed = true;
      return {
        ...c,
        skill_id: undefined,
        skill_name: undefined,
        skill_name_en: undefined,
        skill_enabled: undefined,
      };
    }

    if (
      c.skill_id === b.skill_id &&
      c.skill_name === b.skill_name &&
      c.skill_name_en === b.skill_name_en &&
      c.skill_enabled === b.skill_enabled
    ) {
      return c;
    }

    changed = true;
    return {
      ...c,
      skill_id: b.skill_id,
      skill_name: b.skill_name,
      skill_name_en: b.skill_name_en,
      skill_enabled: b.skill_enabled,
    };
  });

  return changed ? next : existing;
}

export function defaultMenu(id: string, parentId: string | null, order = 0): InteractionMenu {
  return {
    id,
    parent_id: parentId,
    order,
    title: '',
    title_en: '',
    enabled: true,
    header: { mode: 'text', text: '', parse_mode: 'HTML', media_url: '' },
    layout: {
      columns: 2,
      pagination: { enabled: false, page_size: 8 },
      show_back: true,
      show_close: true,
    },
    buttons: [],
    on_enter: [],
    access: { visibility: 'all', whitelist_user_ids: [], denied_text: '' },
  };
}

export function defaultButton(id: string): InteractionButton {
  return {
    id,
    text: '',
    text_en: '',
    enabled: true,
    row: 0,
    col: 0,
    behavior: {
      type: 'run_actions',
      run_actions: {
        actions: [],
        answer_callback: { text: '', show_alert: false },
      },
    },
    condition: null,
  };
}

/** 扁平化树（DFS，带 depth），用于 dnd-kit 排序与渲染 */
export interface FlatMenu {
  id: string;
  parentId: string | null;
  depth: number;
  node: InteractionMenu;
}

export function flattenMenus(
  menus: InteractionMenu[],
  parentId: string | null = null,
  depth = 0,
  acc: FlatMenu[] = [],
): FlatMenu[] {
  const children = menus
    .filter((m) => m.parent_id === parentId)
    .sort((a, b) => a.order - b.order);
  for (const node of children) {
    acc.push({ id: node.id, parentId, depth, node });
    flattenMenus(menus, node.id, depth + 1, acc);
  }
  return acc;
}

/** 由扁平列表重建菜单森林（产出全新对象，不污染原 state） */
export function unflattenMenus(flat: FlatMenu[]): InteractionMenu[] {
  const result: InteractionMenu[] = [];
  const visit = (parentId: string | null) => {
    const kids = flat.filter((f) => f.parentId === parentId);
    kids.forEach((f, idx) => {
      result.push({ ...f.node, parent_id: f.parentId, order: idx });
      visit(f.id);
    });
  };
  visit(null);
  return result;
}

/** 删除节点及其全部后代 */
export function removeWithDescendants(menus: InteractionMenu[], id: string): InteractionMenu[] {
  const toRemove = new Set<string>();
  const collect = (pid: string) => {
    toRemove.add(pid);
    menus.filter((m) => m.parent_id === pid).forEach((c) => collect(c.id));
  };
  collect(id);
  return menus.filter((m) => !toRemove.has(m.id));
}

/** 取某父节点下的直接子节点，按 order 排序 */
export function siblingsOf(menus: InteractionMenu[], parentId: string | null): InteractionMenu[] {
  return menus
    .filter((m) => m.parent_id === parentId)
    .sort((a, b) => a.order - b.order);
}

/** 返回当前节点在某节点子树中的最大深度（用于 5 级上限校验） */
export function maxDepthUnder(menus: InteractionMenu[], id: string): number {
  let depth = 0;
  const walk = (pid: string | null, d: number) => {
    depth = Math.max(depth, d);
    menus.filter((m) => m.parent_id === pid).forEach((c) => walk(c.id, d + 1));
  };
  walk(id, 1);
  return depth;
}
