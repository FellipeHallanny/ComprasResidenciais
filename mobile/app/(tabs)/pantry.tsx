import { useState, useEffect, useCallback } from 'react';
import { View, Text, FlatList, TouchableOpacity, RefreshControl, ActivityIndicator, Alert } from 'react-native';
import { Package, AlertTriangle, CheckCircle2, XCircle, Store } from 'lucide-react-native';
import { api } from '../../services/api';
import type { PantryItemView, PantryItemStatus } from '../../types';

export default function PantryScreen() {
  const [items, setItems] = useState<PantryItemView[]>([]);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [filter, setFilter] = useState<'ALL' | 'ALERT'>('ALL');

  const loadPantry = useCallback(async () => {
    try {
      const data = await api.getPantryItems();
      setItems(data);
    } catch (err: any) {
      console.log('[Pantry Load Error]', err.message);
    } finally {
      setLoading(false);
      setRefreshing(false);
    }
  }, []);

  useEffect(() => {
    loadPantry();
  }, [loadPantry]);

  const handleStatusToggle = async (item: PantryItemView) => {
    let nextStatus: PantryItemStatus = 'IN_STOCK';
    if (item.status === 'IN_STOCK') nextStatus = 'RUNNING_LOW';
    else if (item.status === 'RUNNING_LOW') nextStatus = 'OUT_OF_STOCK';
    else nextStatus = 'IN_STOCK';

    setItems((prev) =>
      prev.map((i) => (i.id === item.id ? { ...i, status: nextStatus } : i))
    );

    try {
      await api.updatePantryStatus(item.id, nextStatus);
    } catch {
      loadPantry();
    }
  };

  const filteredItems = items.filter((it) => {
    if (filter === 'ALERT') {
      return it.status === 'RUNNING_LOW' || it.status === 'OUT_OF_STOCK';
    }
    return true;
  });

  const alertCount = items.filter((it) => it.status === 'RUNNING_LOW' || it.status === 'OUT_OF_STOCK').length;

  return (
    <View className="flex-1 bg-dark-900 px-4 pt-3">
      {/* Cabeçalho */}
      <View className="flex-row items-center justify-between mb-3">
        <View>
          <Text className="text-xl font-bold text-white">Despensa Inteligente</Text>
          <Text className="text-slate-400 text-xs">
            {items.length} itens mapeados • {alertCount} precisam de reposição
          </Text>
        </View>

        {/* Filtros Rápidos */}
        <View className="flex-row bg-dark-800 border border-dark-700 rounded-xl p-1">
          <TouchableOpacity
            onPress={() => setFilter('ALL')}
            className={`px-3 py-1.5 rounded-lg ${filter === 'ALL' ? 'bg-emerald-500' : ''}`}
          >
            <Text className={`text-xs font-semibold ${filter === 'ALL' ? 'text-white' : 'text-slate-400'}`}>
              Todos
            </Text>
          </TouchableOpacity>
          <TouchableOpacity
            onPress={() => setFilter('ALERT')}
            className={`px-3 py-1.5 rounded-lg ${filter === 'ALERT' ? 'bg-amber-500' : ''}`}
          >
            <Text className={`text-xs font-semibold ${filter === 'ALERT' ? 'text-white' : 'text-slate-400'}`}>
              Reposição ({alertCount})
            </Text>
          </TouchableOpacity>
        </View>
      </View>

      {loading ? (
        <ActivityIndicator size="small" color="#10b981" className="py-12" />
      ) : filteredItems.length === 0 ? (
        <View className="bg-dark-800 border border-dark-700 rounded-2xl p-8 items-center justify-center my-6">
          <Package size={40} color="#64748b" className="mb-2" />
          <Text className="text-slate-300 font-semibold text-sm">Nenhum item encontrado</Text>
          <Text className="text-slate-500 text-xs text-center mt-1">
            {filter === 'ALERT'
              ? 'Todos os mantimentos da despensa estão com estoque normal!'
              : 'Cadastre notas fiscais para alimentar o estoque automaticamente.'}
          </Text>
        </View>
      ) : (
        <FlatList
          data={filteredItems}
          keyExtractor={(item) => item.id}
          refreshControl={
            <RefreshControl refreshing={refreshing} onRefresh={() => { setRefreshing(true); loadPantry(); }} tintColor="#10b981" />
          }
          renderItem={({ item }) => {
            const isOutOfStock = item.status === 'OUT_OF_STOCK';
            const isLow = item.status === 'RUNNING_LOW';

            return (
              <View className="bg-dark-800 border border-dark-700 rounded-xl p-4 mb-2.5">
                <View className="flex-row items-center justify-between mb-2">
                  <View className="flex-1 mr-2">
                    <Text className="text-white font-semibold text-sm" numberOfLines={1}>
                      {item.product_name}
                    </Text>
                    <Text className="text-slate-400 text-xs mt-0.5">
                      {item.category || 'Geral'} • Unidade: {item.base_unit}
                    </Text>
                  </View>

                  {/* Botão de Toggle de Status */}
                  <TouchableOpacity
                    onPress={() => handleStatusToggle(item)}
                    className={`flex-row items-center px-2.5 py-1 rounded-lg border ${
                      isOutOfStock
                        ? 'bg-rose-500/10 border-rose-500/30'
                        : isLow
                        ? 'bg-amber-500/10 border-amber-500/30'
                        : 'bg-emerald-500/10 border-emerald-500/30'
                    }`}
                  >
                    {isOutOfStock ? (
                      <>
                        <XCircle size={13} color="#f43f5e" />
                        <Text className="text-rose-400 text-[10px] font-bold ml-1 uppercase">Esgotado</Text>
                      </>
                    ) : isLow ? (
                      <>
                        <AlertTriangle size={13} color="#f59e0b" />
                        <Text className="text-amber-400 text-[10px] font-bold ml-1 uppercase">Acabando</Text>
                      </>
                    ) : (
                      <>
                        <CheckCircle2 size={13} color="#10b981" />
                        <Text className="text-emerald-400 text-[10px] font-bold ml-1 uppercase">Em Estoque</Text>
                      </>
                    )}
                  </TouchableOpacity>
                </View>

                {/* Rodapé com Menor Preço e Loja */}
                <View className="flex-row items-center justify-between border-t border-dark-700/60 pt-2.5 mt-1">
                  <View className="flex-row items-center">
                    <Store size={12} color="#94a3b8" />
                    <Text className="text-slate-400 text-xs ml-1" numberOfLines={1}>
                      Melhor loja: <Text className="text-slate-200 font-medium">{item.cheapest_store_name || 'N/A'}</Text>
                    </Text>
                  </View>

                  {item.lowest_price_per_unit > 0 && (
                    <Text className="text-emerald-400 text-xs font-bold font-mono">
                      R$ {item.lowest_price_per_unit.toFixed(2)}/{item.base_unit}
                    </Text>
                  )}
                </View>
              </View>
            );
          }}
        />
      )}
    </View>
  );
}
