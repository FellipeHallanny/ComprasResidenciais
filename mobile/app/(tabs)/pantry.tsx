import { useState, useCallback, useMemo } from 'react';
import {
  View,
  Text,
  FlatList,
  TouchableOpacity,
  RefreshControl,
  ActivityIndicator,
  Alert,
  TextInput,
  ScrollView,
} from 'react-native';
import { useFocusEffect, useRouter } from 'expo-router';
import {
  Package,
  Store,
  RefreshCw,
  Search,
  Calendar,
  ShoppingCart,
  Bell,
  BellOff,
} from 'lucide-react-native';
import { api } from '../../services/api';
import { formatBRL, formatDateBR, normalizeSearchText } from '../../services/format';
import { storage } from '../../services/storage';
import { mergePantryItemIntoList } from '../../services/shopping';
import type { PantryItemView, PantryItemStatus, ShoppingListItem } from '../../types';

type StatusFilter = 'ALL' | 'OUT_OF_STOCK' | 'RUNNING_LOW' | 'IN_STOCK';

export default function PantryScreen() {
  const router = useRouter();
  const [items, setItems] = useState<PantryItemView[]>([]);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [recalculating, setRecalculating] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const [statusFilter, setStatusFilter] = useState<StatusFilter>('ALL');
  const [selectedCategory, setSelectedCategory] = useState('ALL');
  const [searchQuery, setSearchQuery] = useState('');

  const loadPantry = useCallback(async (isPull = false) => {
    if (!isPull) setLoading(true);
    setErrorMsg(null);
    try {
      const data = await api.getPantryItems();
      setItems(data);
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : 'Falha ao carregar despensa.';
      setErrorMsg(msg);
    } finally {
      setLoading(false);
      setRefreshing(false);
    }
  }, []);

  useFocusEffect(
    useCallback(() => {
      loadPantry();
    }, [loadPantry])
  );

  const handleRecalculate = async () => {
    setRecalculating(true);
    try {
      const res = await api.recalculatePantry();
      await loadPantry(true);
      Alert.alert('Despensa Atualizada', res.message || 'Previsões recalculadas com sucesso!');
    } catch (err: unknown) {
      Alert.alert(
        'Erro ao Recalcular',
        err instanceof Error ? err.message : 'Não foi possível recalcular as previsões.'
      );
    } finally {
      setRecalculating(false);
    }
  };

  const handleStatusChange = async (item: PantryItemView, nextStatus: PantryItemStatus) => {
    if (item.status === nextStatus) return;
    const prevStatus = item.status;
    const targetId = item.canonical_product_id || item.id;

    setItems((prev) =>
      prev.map((i) =>
        i.canonical_product_id === item.canonical_product_id ? { ...i, status: nextStatus } : i
      )
    );

    try {
      await api.updatePantryStatus(targetId, nextStatus);
    } catch (err: unknown) {
      setItems((prev) =>
        prev.map((i) =>
          i.canonical_product_id === item.canonical_product_id ? { ...i, status: prevStatus } : i
        )
      );
      Alert.alert(
        'Erro ao Atualizar Status',
        err instanceof Error ? err.message : 'Falha ao salvar o status do produto.'
      );
    }
  };

  const handleToggleMonitored = async (item: PantryItemView) => {
    const nextMonitored = !item.is_monitored;
    const targetId = item.canonical_product_id || item.id;

    setItems((prev) =>
      prev.map((i) =>
        i.canonical_product_id === item.canonical_product_id
          ? { ...i, is_monitored: nextMonitored }
          : i
      )
    );

    try {
      await api.togglePantryMonitored(targetId, nextMonitored);
    } catch (err: unknown) {
      setItems((prev) =>
        prev.map((i) =>
          i.canonical_product_id === item.canonical_product_id
            ? { ...i, is_monitored: !nextMonitored }
            : i
        )
      );
      Alert.alert(
        'Erro ao Atualizar Monitoramento',
        err instanceof Error ? err.message : 'Falha ao alterar monitoramento.'
      );
    }
  };

  const handleAddToList = async (item: PantryItemView) => {
    const current = (await storage.getOfflineShoppingList<ShoppingListItem[]>()) ?? [];
    const updated = mergePantryItemIntoList(current, item);
    await storage.setOfflineShoppingList(updated);
    router.push('/shopping-list');
  };

  // Mesma regra do frontend (PantryView.svelte): contadores consideram apenas itens monitorados
  const stats = useMemo(() => {
    const monitored = items.filter((it) => it.is_monitored);
    return {
      monitored: monitored.length,
      outOfStock: monitored.filter((it) => it.status === 'OUT_OF_STOCK').length,
      runningLow: monitored.filter((it) => it.status === 'RUNNING_LOW').length,
      inStock: monitored.filter((it) => it.status === 'IN_STOCK').length,
    };
  }, [items]);

  const categories = useMemo(() => {
    const set = new Set<string>();
    for (const it of items) {
      set.add(it.category || 'Geral');
    }
    return ['ALL', ...Array.from(set).sort()];
  }, [items]);

  const filteredItems = useMemo(() => {
    const q = normalizeSearchText(searchQuery.trim());
    return items.filter((it) => {
      if (statusFilter !== 'ALL') {
        if (!it.is_monitored || it.status !== statusFilter) return false;
      }
      if (selectedCategory !== 'ALL' && (it.category || 'Geral') !== selectedCategory) {
        return false;
      }
      if (q) {
        return (
          normalizeSearchText(it.product_name).includes(q) ||
          normalizeSearchText(it.category).includes(q) ||
          normalizeSearchText(it.cheapest_store_name).includes(q)
        );
      }
      return true;
    });
  }, [items, statusFilter, selectedCategory, searchQuery]);

  return (
    <View className="flex-1 bg-dark-900 px-4 pt-3">
      {/* Cabeçalho + Recalcular */}
      <View className="flex-row items-center justify-between mb-3">
        <View className="flex-1 mr-2">
          <Text className="text-xl font-bold text-white">Despensa Inteligente</Text>
          <Text className="text-slate-400 text-xs">
            {stats.monitored} monitorados • {stats.outOfStock + stats.runningLow} para repor
          </Text>
        </View>

        <TouchableOpacity
          onPress={handleRecalculate}
          disabled={recalculating}
          className="bg-dark-800 border border-dark-700 px-3 py-2 rounded-xl flex-row items-center"
        >
          {recalculating ? (
            <ActivityIndicator size="small" color="#10b981" />
          ) : (
            <RefreshCw size={14} color="#10b981" />
          )}
          <Text className="text-slate-200 text-xs font-semibold ml-1.5">Recalcular</Text>
        </TouchableOpacity>
      </View>

      {errorMsg && (
        <View className="bg-rose-500/10 border border-rose-500/30 rounded-xl p-3 mb-3 flex-row items-center justify-between">
          <Text className="text-rose-300 text-xs flex-1 mr-2">{errorMsg}</Text>
          <TouchableOpacity onPress={() => loadPantry()}>
            <Text className="text-rose-200 text-xs font-bold underline">Tentar</Text>
          </TouchableOpacity>
        </View>
      )}

      {/* Filtros de Status (KPIs clicáveis) */}
      <View className="flex-row gap-1.5 mb-2.5">
        {(
          [
            { key: 'ALL', label: `Todos (${items.length})`, activeBg: 'bg-emerald-500' },
            { key: 'OUT_OF_STOCK', label: `Esgotado (${stats.outOfStock})`, activeBg: 'bg-rose-500' },
            { key: 'RUNNING_LOW', label: `Acabando (${stats.runningLow})`, activeBg: 'bg-amber-500' },
            { key: 'IN_STOCK', label: `OK (${stats.inStock})`, activeBg: 'bg-emerald-600' },
          ] as const
        ).map((tab) => {
          const active = statusFilter === tab.key;
          return (
            <TouchableOpacity
              key={tab.key}
              onPress={() => setStatusFilter(active && tab.key !== 'ALL' ? 'ALL' : tab.key)}
              className={`flex-1 py-2 rounded-xl items-center border ${
                active ? `${tab.activeBg} border-transparent` : 'bg-dark-800 border-dark-700'
              }`}
            >
              <Text
                className={`text-[10px] font-bold ${active ? 'text-white' : 'text-slate-400'}`}
                numberOfLines={1}
              >
                {tab.label}
              </Text>
            </TouchableOpacity>
          );
        })}
      </View>

      {/* Busca + Categorias */}
      <View className="flex-row items-center bg-dark-800 border border-dark-700 rounded-xl px-3 mb-2.5">
        <Search size={15} color="#64748b" />
        <TextInput
          value={searchQuery}
          onChangeText={setSearchQuery}
          placeholder="Buscar na despensa..."
          placeholderTextColor="#64748b"
          className="flex-1 text-white text-xs py-2.5 ml-2"
        />
      </View>

      {categories.length > 2 && (
        <View className="mb-2.5">
          <ScrollView horizontal showsHorizontalScrollIndicator={false}>
            <View className="flex-row gap-1.5">
              {categories.map((cat) => {
                const active = selectedCategory === cat;
                return (
                  <TouchableOpacity
                    key={cat}
                    onPress={() => setSelectedCategory(cat)}
                    className={`px-3 py-1.5 rounded-lg border ${
                      active
                        ? 'bg-emerald-500/20 border-emerald-500/50'
                        : 'bg-dark-800 border-dark-700'
                    }`}
                  >
                    <Text
                      className={`text-[11px] font-semibold ${
                        active ? 'text-emerald-300' : 'text-slate-400'
                      }`}
                    >
                      {cat === 'ALL' ? 'Todas' : cat}
                    </Text>
                  </TouchableOpacity>
                );
              })}
            </View>
          </ScrollView>
        </View>
      )}

      {loading ? (
        <ActivityIndicator size="small" color="#10b981" className="py-12" />
      ) : filteredItems.length === 0 ? (
        <View className="bg-dark-800 border border-dark-700 rounded-2xl p-8 items-center justify-center my-6">
          <Package size={40} color="#64748b" className="mb-2" />
          <Text className="text-slate-300 font-semibold text-sm">Nenhum item encontrado</Text>
          <Text className="text-slate-500 text-xs text-center mt-1">
            {searchQuery || statusFilter !== 'ALL' || selectedCategory !== 'ALL'
              ? 'Nenhum item corresponde aos filtros selecionados.'
              : 'Confirme compras para alimentar a previsão da despensa automaticamente.'}
          </Text>
        </View>
      ) : (
        <FlatList
          data={filteredItems}
          keyExtractor={(item) => item.canonical_product_id || item.id}
          refreshControl={
            <RefreshControl
              refreshing={refreshing}
              onRefresh={() => {
                setRefreshing(true);
                loadPantry(true);
              }}
              tintColor="#10b981"
            />
          }
          renderItem={({ item }) => {
            const hasDays = item.days_remaining !== undefined && item.days_remaining !== null;
            const maxDays = Math.max(item.avg_cycle_days || 18, 18);
            const pctRemaining = hasDays
              ? Math.max(0, Math.min(100, ((item.days_remaining ?? 0) / maxDays) * 100))
              : 0;

            return (
              <View
                className={`bg-dark-800 border rounded-xl p-4 mb-2.5 ${
                  item.is_monitored ? 'border-dark-700' : 'border-dark-700/50 opacity-70'
                }`}
              >
                {/* Topo: nome + categoria + botão monitorar */}
                <View className="flex-row items-start justify-between mb-2">
                  <View className="flex-1 mr-2">
                    <Text className="text-white font-semibold text-sm" numberOfLines={2}>
                      {item.product_name}
                    </Text>
                    <Text className="text-slate-400 text-[11px] mt-0.5">
                      {item.category || 'Geral'} • Base: {item.base_unit}
                    </Text>
                  </View>

                  <TouchableOpacity
                    onPress={() => handleToggleMonitored(item)}
                    className={`flex-row items-center px-2 py-1 rounded-lg border ${
                      item.is_monitored
                        ? 'bg-emerald-500/10 border-emerald-500/30'
                        : 'bg-dark-900 border-dark-700'
                    }`}
                    accessibilityLabel={
                      item.is_monitored ? 'Pausar monitoramento' : 'Ativar monitoramento'
                    }
                  >
                    {item.is_monitored ? (
                      <Bell size={12} color="#10b981" />
                    ) : (
                      <BellOff size={12} color="#64748b" />
                    )}
                    <Text
                      className={`text-[10px] font-semibold ml-1 ${
                        item.is_monitored ? 'text-emerald-300' : 'text-slate-500'
                      }`}
                    >
                      {item.is_monitored ? 'Ativo' : 'Pausado'}
                    </Text>
                  </TouchableOpacity>
                </View>

                {/* Autonomia estimada e barra de consumo */}
                <View className="bg-dark-900 border border-dark-700/80 rounded-xl p-2.5 mb-2.5">
                  <View className="flex-row items-center justify-between mb-1.5">
                    <Text className="text-slate-400 text-[11px]">Autonomia estimada</Text>
                    {hasDays ? (
                      <Text
                        className={`text-[11px] font-bold ${
                          (item.days_remaining ?? 0) <= 0
                            ? 'text-rose-400'
                            : (item.days_remaining ?? 0) <= 3
                            ? 'text-amber-400'
                            : 'text-emerald-400'
                        }`}
                      >
                        {(item.days_remaining ?? 0) <= 0
                          ? '0 dias (Venceu)'
                          : `~${item.days_remaining} ${item.days_remaining === 1 ? 'dia' : 'dias'} restantes`}
                      </Text>
                    ) : item.avg_cycle_days ? (
                      <Text className="text-slate-300 text-[11px] font-semibold">
                        Ciclo ~{Math.round(item.avg_cycle_days)} dias
                      </Text>
                    ) : (
                      <Text className="text-slate-500 text-[11px]">Sem histórico suficiente</Text>
                    )}
                  </View>

                  {hasDays && (
                    <View className="h-1.5 bg-dark-700 rounded-full overflow-hidden mb-2">
                      <View
                        className={`h-full rounded-full ${
                          item.status === 'OUT_OF_STOCK'
                            ? 'bg-rose-500'
                            : item.status === 'RUNNING_LOW'
                            ? 'bg-amber-500'
                            : 'bg-emerald-500'
                        }`}
                        style={{ width: `${pctRemaining}%` }}
                      />
                    </View>
                  )}

                  <View className="flex-row items-center justify-between">
                    <View className="flex-row items-center">
                      <Calendar size={11} color="#64748b" />
                      <Text className="text-slate-400 text-[10px] ml-1">
                        Última: {formatDateBR(item.last_purchased_at, { day: '2-digit', month: 'short' }, 'N/A')}
                      </Text>
                    </View>
                    <Text className="text-slate-400 text-[10px]">
                      {item.avg_cycle_days
                        ? `Ciclo: a cada ${Math.round(item.avg_cycle_days)}d`
                        : `${item.total_purchases || 1} compra reg.`}
                    </Text>
                  </View>
                </View>

                {/* Melhor loja e preço */}
                {item.lowest_price_per_unit > 0 && (
                  <View className="flex-row items-center justify-between mb-2.5">
                    <View className="flex-row items-center flex-1 mr-2">
                      <Store size={12} color="#94a3b8" />
                      <Text className="text-slate-400 text-xs ml-1" numberOfLines={1}>
                        Melhor loja:{' '}
                        <Text className="text-slate-200 font-medium">
                          {item.cheapest_store_name || 'N/A'}
                        </Text>
                      </Text>
                    </View>
                    <Text className="text-emerald-400 text-xs font-bold font-mono">
                      {formatBRL(item.lowest_price_per_unit)}/{item.base_unit}
                    </Text>
                  </View>
                )}

                {/* Botões diretos de 3 status + Adicionar à Lista */}
                <View className="border-t border-dark-700/60 pt-2.5 gap-2">
                  <View className="flex-row gap-1.5">
                    {(
                      [
                        { status: 'IN_STOCK', label: 'Estoque', active: 'bg-emerald-600 border-emerald-500' },
                        { status: 'RUNNING_LOW', label: 'Acabando', active: 'bg-amber-500 border-amber-400' },
                        { status: 'OUT_OF_STOCK', label: 'Esgotado', active: 'bg-rose-600 border-rose-500' },
                      ] as const
                    ).map((opt) => {
                      const isSelected = item.status === opt.status;
                      return (
                        <TouchableOpacity
                          key={opt.status}
                          onPress={() => handleStatusChange(item, opt.status)}
                          className={`flex-1 py-1.5 rounded-lg items-center border ${
                            isSelected ? opt.active : 'bg-dark-900 border-dark-700'
                          }`}
                        >
                          <Text
                            className={`text-[11px] font-bold ${
                              isSelected ? 'text-white' : 'text-slate-400'
                            }`}
                          >
                            {opt.label}
                          </Text>
                        </TouchableOpacity>
                      );
                    })}
                  </View>

                  <TouchableOpacity
                    onPress={() => handleAddToList(item)}
                    className="bg-emerald-500/15 border border-emerald-500/30 py-2 rounded-xl flex-row items-center justify-center"
                  >
                    <ShoppingCart size={13} color="#10b981" />
                    <Text className="text-emerald-300 text-xs font-semibold ml-1.5">
                      Adicionar à Lista de Compras
                    </Text>
                  </TouchableOpacity>
                </View>
              </View>
            );
          }}
        />
      )}
    </View>
  );
}
