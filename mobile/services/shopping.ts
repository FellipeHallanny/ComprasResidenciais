import type { CatalogItemView, PantryItemView, ShoppingListItem } from '../types';
import { formatBRL } from './format';

export interface ShoppingStoreGroup {
  storeName: string;
  storeAddress?: string;
  items: ShoppingListItem[];
  subtotal: number;
}

export function isPantryAlertItem(item: PantryItemView): boolean {
  return Boolean(
    item.is_monitored && (item.status === 'OUT_OF_STOCK' || item.status === 'RUNNING_LOW')
  );
}

export function mergeCatalogItemIntoList(
  current: ShoppingListItem[],
  product: CatalogItemView
): ShoppingListItem[] {
  const existingIdx = current.findIndex((i) => i.canonical_product_id === product.id);
  if (existingIdx >= 0) {
    return current.map((i, idx) =>
      idx === existingIdx
        ? {
            ...i,
            quantity: i.quantity + 1,
            is_checked: false,
            preferred_store: product.cheapest_store_name || i.preferred_store,
            preferred_store_address: product.cheapest_store_address || i.preferred_store_address,
            estimated_price:
              product.lowest_price_per_unit > 0
                ? product.lowest_price_per_unit
                : i.estimated_price,
          }
        : i
    );
  }

  return [
    {
      id: `prod_${product.id}`,
      canonical_product_id: product.id,
      product_name: product.name,
      quantity: 1,
      unit: product.base_unit || 'un',
      preferred_store: product.cheapest_store_name || undefined,
      preferred_store_address: product.cheapest_store_address || undefined,
      estimated_price: product.lowest_price_per_unit > 0 ? product.lowest_price_per_unit : undefined,
      is_checked: false,
    },
    ...current,
  ];
}

export function mergePantryItemIntoList(
  current: ShoppingListItem[],
  item: PantryItemView
): ShoppingListItem[] {
  const existingIdx = current.findIndex(
    (i) => i.canonical_product_id === item.canonical_product_id
  );
  if (existingIdx >= 0) {
    return current.map((i, idx) =>
      idx === existingIdx ? { ...i, quantity: i.quantity + 1, is_checked: false } : i
    );
  }

  return [
    {
      id: `prod_${item.canonical_product_id}`,
      canonical_product_id: item.canonical_product_id,
      product_name: item.product_name,
      quantity: 1,
      unit: item.base_unit || 'un',
      preferred_store: item.cheapest_store_name || undefined,
      estimated_price: item.lowest_price_per_unit > 0 ? item.lowest_price_per_unit : undefined,
      is_checked: false,
    },
    ...current,
  ];
}

export function groupShoppingListByStore(items: ShoppingListItem[]): ShoppingStoreGroup[] {
  const groups = new Map<string, ShoppingStoreGroup>();

  for (const item of items) {
    const storeName = item.preferred_store?.trim() || 'Sem Histórico (Qualquer Loja)';
    let group = groups.get(storeName);
    if (!group) {
      group = {
        storeName,
        storeAddress: item.preferred_store_address,
        items: [],
        subtotal: 0,
      };
      groups.set(storeName, group);
    } else if (!group.storeAddress && item.preferred_store_address) {
      group.storeAddress = item.preferred_store_address;
    }

    group.items.push(item);
    const unitPrice = item.estimated_price && item.estimated_price > 0 ? item.estimated_price : 0;
    group.subtotal += unitPrice * (item.quantity || 1);
  }

  return Array.from(groups.values());
}

export function mergePantryAlertsIntoList(
  current: ShoppingListItem[],
  alerts: PantryItemView[],
  catalog: CatalogItemView[]
): ShoppingListItem[] {
  const existingProductIds = new Set(
    current
      .map((item) => item.canonical_product_id)
      .filter((id): id is string => Boolean(id))
  );

  const additions: ShoppingListItem[] = [];
  for (const alert of alerts) {
    if (!isPantryAlertItem(alert)) continue;
    if (existingProductIds.has(alert.canonical_product_id)) continue;

    const catalogMatch = catalog.find((c) => c.id === alert.canonical_product_id);
    additions.push({
      id: `prod_${alert.canonical_product_id}`,
      canonical_product_id: alert.canonical_product_id,
      product_name: alert.product_name,
      quantity: 1,
      unit: catalogMatch?.base_unit || alert.base_unit || 'un',
      preferred_store: catalogMatch?.cheapest_store_name || alert.cheapest_store_name || undefined,
      preferred_store_address: catalogMatch?.cheapest_store_address || undefined,
      estimated_price:
        catalogMatch?.lowest_price_per_unit || alert.lowest_price_per_unit || undefined,
      is_checked: false,
    });
    existingProductIds.add(alert.canonical_product_id);
  }

  return [...additions, ...current];
}

export function formatShoppingListShareText(items: ShoppingListItem[]): string {
  const pending = items.filter((i) => !i.is_checked);
  const target = pending.length > 0 ? pending : items;
  if (target.length === 0) return 'Lista de compras vazia.';

  const groups = groupShoppingListByStore(target);
  const lines: string[] = ['🛒 *Lista de Compras — Pechincha*', ''];
  let total = 0;

  for (const group of groups) {
    lines.push(`📍 *${group.storeName}*`);
    for (const item of group.items) {
      const pricePart =
        item.estimated_price && item.estimated_price > 0
          ? ` (~${formatBRL(item.estimated_price * item.quantity)})`
          : '';
      lines.push(`  • ${item.quantity} ${item.unit} — ${item.product_name}${pricePart}`);
    }
    if (group.subtotal > 0) {
      lines.push(`  Subtotal estimado: ${formatBRL(group.subtotal)}`);
      total += group.subtotal;
    }
    lines.push('');
  }

  if (total > 0) {
    lines.push(`💰 *Total estimado: ${formatBRL(total)}*`);
  }

  return lines.join('\n').trim();
}
