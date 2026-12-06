import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import {
  groupShoppingListByStore,
  mergePantryAlertsIntoList,
  mergePantryItemIntoList,
  formatShoppingListShareText,
} from '../shopping';
import type { CatalogItemView, PantryItemView, ShoppingListItem } from '../../types';

describe('shopping.ts (lista de compras inteligente e alertas da despensa)', () => {
  it('agrupa itens por loja e soma subtotais corretamente', () => {
    const items: ShoppingListItem[] = [
      { id: '1', product_name: 'Arroz', quantity: 2, unit: 'kg', preferred_store: 'Atacadão', estimated_price: 10, is_checked: false },
      { id: '2', product_name: 'Feijão', quantity: 1, unit: 'kg', preferred_store: 'Atacadão', estimated_price: 8, is_checked: false },
      { id: '3', product_name: 'Pão', quantity: 1, unit: 'un', is_checked: false },
    ];

    const groups = groupShoppingListByStore(items);
    assert.equal(groups.length, 2);
    assert.equal(groups[0].storeName, 'Atacadão');
    assert.equal(groups[0].subtotal, 28);
    assert.equal(groups[1].storeName, 'Sem Histórico (Qualquer Loja)');
    assert.equal(groups[1].subtotal, 0);
  });

  it('adiciona apenas alertas monitorados (OUT_OF_STOCK/RUNNING_LOW) sem duplicar produtos já na lista', () => {
    const current: ShoppingListItem[] = [
      { id: 'prod_p1', canonical_product_id: 'p1', product_name: 'Leite', quantity: 2, unit: 'L', is_checked: false },
    ];
    const alerts: PantryItemView[] = [
      { id: 'a1', canonical_product_id: 'p1', product_name: 'Leite', category: 'Laticínios', base_unit: 'L', status: 'OUT_OF_STOCK', is_monitored: true, alert_threshold_days: 3, lowest_price_per_unit: 5, cheapest_store_name: 'Assaí', total_purchases: 3 },
      { id: 'a2', canonical_product_id: 'p2', product_name: 'Café', category: 'Mercearia', base_unit: 'kg', status: 'RUNNING_LOW', is_monitored: true, alert_threshold_days: 3, lowest_price_per_unit: 30, cheapest_store_name: 'Carrefour', total_purchases: 4 },
      { id: 'a3', canonical_product_id: 'p3', product_name: 'Azeite', category: 'Mercearia', base_unit: 'L', status: 'OUT_OF_STOCK', is_monitored: false, alert_threshold_days: 3, lowest_price_per_unit: 40, cheapest_store_name: 'Carrefour', total_purchases: 2 },
      { id: 'a4', canonical_product_id: 'p4', product_name: 'Sal', category: 'Mercearia', base_unit: 'kg', status: 'IN_STOCK', is_monitored: true, alert_threshold_days: 3, lowest_price_per_unit: 3, cheapest_store_name: 'Assaí', total_purchases: 1 },
    ];
    const catalog: CatalogItemView[] = [
      { id: 'p2', name: 'Café', category: 'Mercearia', base_unit: 'kg', lowest_price_per_unit: 29.5, cheapest_store_name: 'Atacadão', total_purchases: 4 },
    ];

    const merged = mergePantryAlertsIntoList(current, alerts, catalog);
    assert.equal(merged.length, 2);
    assert.equal(merged[0].canonical_product_id, 'p2');
    assert.equal(merged[0].preferred_store, 'Atacadão');
    assert.equal(merged[0].estimated_price, 29.5);
  });

  it('incrementa quantidade quando item da despensa já está na lista', () => {
    const current: ShoppingListItem[] = [
      { id: 'prod_p1', canonical_product_id: 'p1', product_name: 'Leite', quantity: 1, unit: 'L', is_checked: true },
    ];
    const pantryItem: PantryItemView = {
      id: 'a1', canonical_product_id: 'p1', product_name: 'Leite', category: 'Laticínios',
      base_unit: 'L', status: 'OUT_OF_STOCK', is_monitored: true, alert_threshold_days: 3,
      lowest_price_per_unit: 5, cheapest_store_name: 'Assaí', total_purchases: 3,
    };

    const updated = mergePantryItemIntoList(current, pantryItem);
    assert.equal(updated.length, 1);
    assert.equal(updated[0].quantity, 2);
    assert.equal(updated[0].is_checked, false);
  });

  it('gera texto compartilhável agrupado por loja apenas com itens pendentes', () => {
    const items: ShoppingListItem[] = [
      { id: '1', product_name: 'Café', quantity: 1, unit: 'kg', preferred_store: 'Carrefour', estimated_price: 25, is_checked: false },
      { id: '2', product_name: 'Sabão', quantity: 1, unit: 'un', preferred_store: 'Assaí', estimated_price: 12, is_checked: true },
    ];

    const text = formatShoppingListShareText(items);
    assert.match(text, /Carrefour/);
    assert.match(text, /Café/);
    assert.doesNotMatch(text, /Sabão/);
    assert.match(text, /Total estimado/);
  });
});
