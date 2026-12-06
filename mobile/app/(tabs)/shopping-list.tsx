import { useState, useCallback, useMemo } from 'react';
import {
  View,
  Text,
  FlatList,
  ScrollView,
  TouchableOpacity,
  TextInput,
  ActivityIndicator,
  Share,
  Alert,
} from 'react-native';
import { useFocusEffect } from 'expo-router';
import {
  Check,
  Plus,
  Minus,
  Trash2,
  WifiOff,
  Store,
  Search,
  Share2,
  Package,
  Layers,
} from 'lucide-react-native';
import { api } from '../../services/api';
import { storage } from '../../services/storage';
import { formatBRL, formatDateBR, normalizeSearchText } from '../../services/format';
import {
  isPantryAlertItem,
  mergeCatalogItemIntoList,
  mergePantryAlertsIntoList,
  groupShoppingListByStore,
  formatShoppingListShareText,
} from '../../services/shopping';
import type { CatalogItemView, PantryItemView, ShoppingListItem } from '../../types';

type TabMode = 'list' | 'catalog';
type SortMode = 'alpha' | 'price' | 'purchases';

export default function ShoppingListScreen() {
  const [tab, setTab] = useState<TabMode>('list');
  const [items, setItems] = useState<ShoppingListItem[]>([]);
  const [catalog, setCatalog] = useState<CatalogItemView[]>([]);
  const [pantryAlerts, setPantryAlerts] = useState<PantryItemView[]>([]);

  const [loading, setLoading] = useState(true);
  const [isOffline, setIsOffline] = useState(false);
  const [groupByStore, setGroupByStore] = useState(false);

  const [newItemName, setNewItemName] = useState('');
  const [searchQuery, setSearchQuery] = useState('');
  const [selectedCategory, setSelectedCategory] = useState('ALL');
  const [sortBy, setSortBy] = useState<SortMode>('alpha');

  const persistList = useCallback((updated: ShoppingListItem[]) => {
    setItems(updated);
    storage.setOfflineShoppingList(updated);
  }, []);

  const loadData = useCallback(async () => {
    setLoading(true);
    try {
      const savedList = await storage.getOfflineShoppingList<ShoppingListItem[]>();
      // Respeita lista vazia [] sem ressuscitar itens falsos
      setItems(Array.isArray(savedList) ? savedList : []);

      try {
        const [catData, pantryData] = await Promise.all([
          api.getCatalogWithPrices(),
          api.getPantryItems().catch(() => []),
        ]);
        setCatalog(catData);
        setPantryAlerts(pantryData.filter(isPantryAlertItem));
        setIsOffline(false);
        storage.setOfflineCatalog(catData);
      } catch {
        // Sem sinal no mercado: usa catálogo em cache local
        const cachedCat = await storage.getOfflineCatalog<CatalogItemView[]>();
        setCatalog(Array.isArray(cachedCat) ? cachedCat : []);
        setIsOffline(true);
      }
    } finally {
      setLoading(false);
    }
  }, []);

  useFocusEffect(
    useCallback(() => {
      loadData();
    }, [loadData])
  );

  const toggleItem = (id: string) => {
    persistList(items.map((item) => (item.id === id ? { ...item, is_checked: !item.is_checked } : item)));
  };

  const changeQty = (id: string, delta: number) => {
    const next = items
      .map((item) => (item.id === id ? { ...item, quantity: item.quantity + delta } : item))
      .filter((item) => item.quantity > 0);
    persistList(next);
  };

  const addCustomItem = () => {
    const trimmed = newItemName.trim();
    if (!trimmed) return;
    const newItem: ShoppingListItem = {
      id: `custom_${Date.now()}`,
      product_name: trimmed,
      quantity: 1,
      unit: 'un',
      is_checked: false,
    };
    persistList([newItem, ...items]);
    setNewItemName('');
  };

  const addCatalogProduct = (product: CatalogItemView) => {
    persistList(mergeCatalogItemIntoList(items, product));
  };

  const addAllPantryAlerts = () => {
    const updated = mergePantryAlertsIntoList(items, pantryAlerts, catalog);
    persistList(updated);
    setTab('list');
  };

  const removeItem = (id: string) => {
    persistList(items.filter((item) => item.id !== id));
  };

  const clearChecked = () => {
    persistList(items.filter((item) => !item.is_checked));
  };

  const handleShare = async () => {
    if (items.length === 0) {
      Alert.alert('Lista vazia', 'Adicione itens antes de compartilhar a lista.');
      return;
    }
    try {
      await Share.share({ message: formatShoppingListShareText(items) });
    } catch {}
  };

  const checkedCount = items.filter((i) => i.is_checked).length;
  const estimatedTotal = useMemo(
    () =>
      items.reduce(
        (sum, it) => sum + (it.estimated_price && it.estimated_price > 0 ? it.estimated_price * it.quantity : 0),
        0
      ),
    [items]
  );

  const grouped = useMemo(() => groupShoppingListByStore(items), [items]);

  const categories = useMemo(() => {
    const set = new Set<string>();
    for (const c of catalog) {
      if (c.category?.trim()) set.add(c.category.trim());
    }
    return ['ALL', ...Array.from(set).sort((a, b) => a.localeCompare(b, 'pt-BR'))];
  }, [catalog]);

  const filteredCatalog = useMemo(() => {
    const q = normalizeSearchText(searchQuery.trim());
    const list = catalog.filter((c) => {
      if (selectedCategory !== 'ALL' && (c.category?.trim() || '') !== selectedCategory) {
        return false;
      }
      if (q) {
        return (
          normalizeSearchText(c.name).includes(q) ||
          normalizeSearchText(c.category).includes(q) ||
          normalizeSearchText(c.cheapest_store_name).includes(q)
        );
      }
      return true;
    });

    return [...list].sort((a, b) => {
      if (sortBy === 'price') {
        const pa = a.lowest_price_per_unit > 0 ? a.lowest_price_per_unit : Number.MAX_VALUE;
        const pb = b.lowest_price_per_unit > 0 ? b.lowest_price_per_unit : Number.MAX_VALUE;
        return pa - pb;
      }
      if (sortBy === 'purchases') {
        return (b.total_purchases || 0) - (a.total_purchases || 0);
      }
      return a.name.localeCompare(b.name, 'pt-BR');
    });
  }, [catalog, searchQuery, selectedCategory, sortBy]);

  const qtyByProductId = useMemo(() => {
    const map = new Map<string, number>();
    for (const it of items) {
      if (it.canonical_product_id) {
        map.set(it.canonical_product_id, it.quantity);
      }
    }
    return map;
  }, [items]);

  const renderListItem = (item: ShoppingListItem) => (
    <View
      key={item.id}
      className={`border rounded-xl p-3 mb-2 flex-row items-center justify-between ${
        item.is_checked
          ? 'bg-dark-800/40 border-dark-700/40 opacity-60'
          : 'bg-dark-800 border-dark-700'
      }`}
    >
      <TouchableOpacity
        onPress={() => toggleItem(item.id)}
        className="flex-row items-center flex-1 mr-2"
      >
        <View
          className={`w-6 h-6 rounded-lg border items-center justify-center mr-3 ${
            item.is_checked ? 'bg-emerald-500 border-emerald-500' : 'border-slate-600 bg-dark-900'
          }`}
        >
          {item.is_checked && <Check size={14} color="#ffffff" />}
        </View>
        <View className="flex-1">
          <Text
            className={`text-sm font-semibold ${
              item.is_checked ? 'line-through text-slate-500' : 'text-slate-100'
            }`}
            numberOfLines={2}
          >
            {item.product_name}
          </Text>
          <View className="flex-row items-center flex-wrap gap-1.5 mt-0.5">
            {item.preferred_store ? (
              <Text className="text-slate-400 text-[11px]" numberOfLines={1}>
                {item.preferred_store}
              </Text>
            ) : null}
            {item.estimated_price && item.estimated_price > 0 ? (
              <Text className="text-emerald-400 text-[11px] font-mono font-semibold">
                {formatBRL(item.estimated_price * item.quantity)}
              </Text>
            ) : null}
          </View>
        </View>
      </TouchableOpacity>

      <View className="flex-row items-center gap-1">
        <TouchableOpacity
          onPress={() => changeQty(item.id, -1)}
          className="w-7 h-7 rounded-lg bg-dark-900 border border-dark-700 items-center justify-center"
        >
          <Minus size={12} color="#cbd5e1" />
        </TouchableOpacity>
        <Text className="text-white text-xs font-mono font-bold w-6 text-center">
          {item.quantity}
        </Text>
        <TouchableOpacity
          onPress={() => changeQty(item.id, 1)}
          className="w-7 h-7 rounded-lg bg-dark-900 border border-dark-700 items-center justify-center"
        >
          <Plus size={12} color="#cbd5e1" />
        </TouchableOpacity>
        <TouchableOpacity onPress={() => removeItem(item.id)} className="p-1.5 ml-0.5">
          <Trash2 size={14} color="#f43f5e" />
        </TouchableOpacity>
      </View>
    </View>
  );

  return (
    <View className="flex-1 bg-dark-900 px-4 pt-3">
      {/* Alternador Minha Lista / Catálogo */}
      <View className="flex-row bg-dark-800 border border-dark-700 rounded-xl p-1 mb-3">
        <TouchableOpacity
          onPress={() => setTab('list')}
          className={`flex-1 py-2 rounded-lg items-center ${tab === 'list' ? 'bg-emerald-500' : ''}`}
        >
          <Text className={`text-xs font-bold ${tab === 'list' ? 'text-slate-950' : 'text-slate-300'}`}>
            Minha Lista ({items.length})
          </Text>
        </TouchableOpacity>
        <TouchableOpacity
          onPress={() => setTab('catalog')}
          className={`flex-1 py-2 rounded-lg items-center ${tab === 'catalog' ? 'bg-emerald-500' : ''}`}
        >
          <Text className={`text-xs font-bold ${tab === 'catalog' ? 'text-slate-950' : 'text-slate-300'}`}>
            Catálogo ({catalog.length})
          </Text>
        </TouchableOpacity>
      </View>

      {/* Banner Offline (só quando sem conexão com API) */}
      {isOffline && (
        <View className="bg-amber-500/10 border border-amber-500/30 rounded-xl px-3 py-2 mb-3 flex-row items-center">
          <WifiOff size={14} color="#f59e0b" />
          <Text className="text-amber-300 text-xs ml-2 flex-1">
            Sem conexão com o servidor — usando lista e catálogo em cache local.
          </Text>
        </View>
      )}

      {/* Alerta da Despensa Inteligente */}
      {pantryAlerts.length > 0 && (
        <View className="bg-amber-500/10 border border-amber-500/25 rounded-xl p-3 mb-3 flex-row items-center justify-between">
          <View className="flex-row items-center flex-1 mr-2">
            <Package size={16} color="#f59e0b" />
            <View className="ml-2 flex-1">
              <Text className="text-white text-xs font-bold">
                {pantryAlerts.length} {pantryAlerts.length === 1 ? 'item em reposição' : 'itens em reposição'}
              </Text>
              <Text className="text-slate-400 text-[11px]" numberOfLines={1}>
                {pantryAlerts.map((a) => a.product_name).join(', ')}
              </Text>
            </View>
          </View>
          <TouchableOpacity
            onPress={addAllPantryAlerts}
            className="bg-amber-500 px-3 py-1.5 rounded-lg"
          >
            <Text className="text-slate-950 text-[11px] font-bold">+ Todos</Text>
          </TouchableOpacity>
        </View>
      )}

      {loading ? (
        <ActivityIndicator size="small" color="#10b981" className="py-12" />
      ) : tab === 'list' ? (
        <>
          {/* Input de item avulso */}
          <View className="flex-row items-center mb-3">
            <TextInput
              value={newItemName}
              onChangeText={setNewItemName}
              placeholder="Adicionar item avulso (ex: Azeite 500ml)"
              placeholderTextColor="#64748b"
              className="flex-1 bg-dark-800 border border-dark-700 text-white rounded-xl px-3.5 py-2.5 text-xs mr-2"
              onSubmitEditing={addCustomItem}
            />
            <TouchableOpacity
              onPress={addCustomItem}
              className="bg-emerald-500 w-10 h-10 rounded-xl items-center justify-center"
            >
              <Plus size={18} color="#090d16" />
            </TouchableOpacity>
          </View>

          {/* Barra de resumo e ações da lista */}
          {items.length > 0 && (
            <View className="flex-row items-center justify-between bg-dark-800 border border-dark-700 rounded-xl px-3 py-2 mb-3">
              <View>
                <Text className="text-emerald-400 text-xs font-bold">
                  {checkedCount}/{items.length} no carrinho
                </Text>
                {estimatedTotal > 0 && (
                  <Text className="text-slate-400 text-[11px]">
                    Est.: {formatBRL(estimatedTotal)}
                  </Text>
                )}
              </View>

              <View className="flex-row items-center gap-1.5">
                <TouchableOpacity
                  onPress={() => setGroupByStore(!groupByStore)}
                  className={`px-2.5 py-1.5 rounded-lg border flex-row items-center ${
                    groupByStore
                      ? 'bg-emerald-500/20 border-emerald-500'
                      : 'bg-dark-900 border-dark-700'
                  }`}
                >
                  <Layers size={12} color={groupByStore ? '#10b981' : '#94a3b8'} />
                  <Text className="text-slate-200 text-[11px] font-semibold ml-1">Por loja</Text>
                </TouchableOpacity>

                <TouchableOpacity
                  onPress={handleShare}
                  className="px-2.5 py-1.5 rounded-lg bg-dark-900 border border-dark-700 flex-row items-center"
                >
                  <Share2 size={12} color="#10b981" />
                  <Text className="text-slate-200 text-[11px] font-semibold ml-1">Enviar</Text>
                </TouchableOpacity>

                {checkedCount > 0 && (
                  <TouchableOpacity
                    onPress={clearChecked}
                    className="px-2 py-1.5 rounded-lg bg-rose-500/15 border border-rose-500/30"
                  >
                    <Text className="text-rose-300 text-[11px] font-semibold">Limpar</Text>
                  </TouchableOpacity>
                )}
              </View>
            </View>
          )}

          {items.length === 0 ? (
            <View className="bg-dark-800 border border-dark-700 rounded-2xl p-8 items-center justify-center my-4">
              <Store size={36} color="#64748b" />
              <Text className="text-slate-200 font-semibold text-sm mt-2">Lista vazia</Text>
              <Text className="text-slate-400 text-xs text-center mt-1 mb-4">
                Adicione produtos do Catálogo (com menor preço por loja) ou digite um item acima.
              </Text>
              <TouchableOpacity
                onPress={() => setTab('catalog')}
                className="bg-emerald-500 px-4 py-2 rounded-xl"
              >
                <Text className="text-slate-950 text-xs font-bold">Abrir Catálogo</Text>
              </TouchableOpacity>
            </View>
          ) : groupByStore ? (
            <ScrollView className="flex-1">
              {grouped.map((g) => (
                <View key={g.storeName} className="mb-4">
                  <View className="flex-row items-center justify-between mb-1.5 px-1">
                    <View className="flex-row items-center flex-1 mr-2">
                      <Store size={13} color="#10b981" />
                      <Text className="text-emerald-300 text-xs font-bold ml-1.5" numberOfLines={1}>
                        {g.storeName}
                      </Text>
                    </View>
                    {g.subtotal > 0 && (
                      <Text className="text-slate-400 text-xs font-mono">
                        {formatBRL(g.subtotal)}
                      </Text>
                    )}
                  </View>
                  {g.items.map(renderListItem)}
                </View>
              ))}
            </ScrollView>
          ) : (
            <FlatList
              data={items}
              keyExtractor={(item) => item.id}
              renderItem={({ item }) => renderListItem(item)}
            />
          )}
        </>
      ) : (
        <>
          {/* Catálogo real com preços históricos */}
          <View className="flex-row items-center bg-dark-800 border border-dark-700 rounded-xl px-3 mb-2">
            <Search size={15} color="#64748b" />
            <TextInput
              value={searchQuery}
              onChangeText={setSearchQuery}
              placeholder="Buscar no catálogo (ex: Arroz, Café, Leite)..."
              placeholderTextColor="#64748b"
              className="flex-1 text-white text-xs py-2.5 ml-2"
            />
          </View>

          <View className="flex-row items-center justify-between mb-2">
            <View className="flex-row gap-1.5">
              {(
                [
                  { id: 'alpha', label: 'A → Z' },
                  { id: 'price', label: 'Menor Preço' },
                  { id: 'purchases', label: 'Mais Comprados' },
                ] as const
              ).map((s) => (
                <TouchableOpacity
                  key={s.id}
                  onPress={() => setSortBy(s.id)}
                  className={`px-2.5 py-1 rounded-lg border ${
                    sortBy === s.id
                      ? 'bg-emerald-500/20 border-emerald-500'
                      : 'bg-dark-800 border-dark-700'
                  }`}
                >
                  <Text
                    className={`text-[10px] font-semibold ${
                      sortBy === s.id ? 'text-emerald-300' : 'text-slate-400'
                    }`}
                  >
                    {s.label}
                  </Text>
                </TouchableOpacity>
              ))}
            </View>
          </View>

          {categories.length > 2 && (
            <View className="mb-2.5">
              <ScrollView horizontal showsHorizontalScrollIndicator={false}>
                <View className="flex-row gap-1.5">
                  {categories.map((cat) => (
                    <TouchableOpacity
                      key={cat}
                      onPress={() => setSelectedCategory(cat)}
                      className={`px-2.5 py-1 rounded-lg border ${
                        selectedCategory === cat
                          ? 'bg-emerald-500 border-emerald-500'
                          : 'bg-dark-800 border-dark-700'
                      }`}
                    >
                      <Text
                        className={`text-[11px] font-semibold ${
                          selectedCategory === cat ? 'text-slate-950' : 'text-slate-300'
                        }`}
                      >
                        {cat === 'ALL' ? 'Todas' : cat}
                      </Text>
                    </TouchableOpacity>
                  ))}
                </View>
              </ScrollView>
            </View>
          )}

          <FlatList
            data={filteredCatalog}
            keyExtractor={(item) => item.id}
            ListEmptyComponent={
              <View className="bg-dark-800 border border-dark-700 rounded-2xl p-8 items-center my-4">
                <Text className="text-slate-300 text-sm font-semibold">Nenhum produto no catálogo</Text>
                <Text className="text-slate-500 text-xs text-center mt-1">
                  Confirme compras para alimentar o catálogo com menores preços.
                </Text>
              </View>
            }
            renderItem={({ item }) => {
              const inListQty = qtyByProductId.get(item.id) || 0;
              return (
                <View className="bg-dark-800 border border-dark-700 rounded-xl p-3.5 mb-2.5">
                  <View className="flex-row items-start justify-between">
                    <View className="flex-1 mr-2">
                      <Text className="text-white font-semibold text-sm" numberOfLines={2}>
                        {item.name}
                      </Text>
                      <Text className="text-slate-400 text-[11px] mt-0.5">
                        {item.category || 'Geral'} • {item.base_unit} • {item.total_purchases} compra(s)
                      </Text>
                    </View>

                    <TouchableOpacity
                      onPress={() => addCatalogProduct(item)}
                      className={`px-3 py-1.5 rounded-lg flex-row items-center ${
                        inListQty > 0
                          ? 'bg-emerald-500/20 border border-emerald-500/40'
                          : 'bg-emerald-500'
                      }`}
                    >
                      <Plus size={12} color={inListQty > 0 ? '#10b981' : '#090d16'} />
                      <Text
                        className={`text-xs font-bold ml-1 ${
                          inListQty > 0 ? 'text-emerald-300' : 'text-slate-950'
                        }`}
                      >
                        {inListQty > 0 ? `Na lista (${inListQty})` : 'Adicionar'}
                      </Text>
                    </TouchableOpacity>
                  </View>

                  <View className="flex-row items-center justify-between border-t border-dark-700/70 pt-2 mt-2">
                    <View className="flex-row items-center flex-1 mr-2">
                      <Store size={12} color="#10b981" />
                      <Text className="text-slate-300 text-xs ml-1.5" numberOfLines={1}>
                        {item.cheapest_store_name || 'Sem histórico'}
                      </Text>
                    </View>
                    {item.lowest_price_per_unit > 0 ? (
                      <Text className="text-emerald-400 text-xs font-bold font-mono">
                        {formatBRL(item.lowest_price_per_unit)}/{item.base_unit}
                      </Text>
                    ) : (
                      <Text className="text-slate-500 text-[11px]">
                        {formatDateBR(item.last_purchased_at, undefined, 'Sem preço')}
                      </Text>
                    )}
                  </View>
                </View>
              );
            }}
          />
        </>
      )}
    </View>
  );
}
