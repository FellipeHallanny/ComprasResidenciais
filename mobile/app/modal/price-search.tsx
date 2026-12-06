import { useState, useEffect } from 'react';
import {
  View,
  Text,
  ScrollView,
  TextInput,
  TouchableOpacity,
  ActivityIndicator,
} from 'react-native';
import { Search, TrendingDown, Store as StoreIcon, Calendar } from 'lucide-react-native';
import { api } from '../../services/api';
import { formatBRL, formatDateBR } from '../../services/format';
import type {
  CanonicalProduct,
  PriceComparisonView,
  MonthlyPriceOscillation,
} from '../../types';

export default function PriceSearchModal() {
  const [query, setQuery] = useState('');
  const [products, setProducts] = useState<CanonicalProduct[]>([]);
  const [searching, setSearching] = useState(false);

  const [selected, setSelected] = useState<CanonicalProduct | null>(null);
  const [comparison, setComparison] = useState<PriceComparisonView | null>(null);
  const [oscillation, setOscillation] = useState<MonthlyPriceOscillation | null>(null);
  const [loadingDetails, setLoadingDetails] = useState(false);

  const runSearch = async (term: string) => {
    setSearching(true);
    try {
      const res = await api.searchProducts(term.trim());
      setProducts(res);
    } catch {
      setProducts([]);
    } finally {
      setSearching(false);
    }
  };

  useEffect(() => {
    runSearch('');
  }, []);

  const handleSelectProduct = async (product: CanonicalProduct) => {
    setSelected(product);
    setLoadingDetails(true);
    try {
      const [comp, osc] = await Promise.all([
        api.getPriceComparison(product.id),
        api.getMonthlyOscillation(product.id),
      ]);
      setComparison(comp);
      setOscillation(osc);
    } catch {
      setComparison(null);
      setOscillation(null);
    } finally {
      setLoadingDetails(false);
    }
  };

  return (
    <ScrollView className="flex-1 bg-dark-900 px-4 pt-3" keyboardShouldPersistTaps="handled">
      {/* Busca semântica */}
      <View className="flex-row items-center mb-3">
        <View className="flex-1 flex-row items-center bg-dark-800 border border-dark-700 rounded-xl px-3 mr-2">
          <Search size={15} color="#64748b" />
          <TextInput
            value={query}
            onChangeText={setQuery}
            onSubmitEditing={() => runSearch(query)}
            placeholder="Buscar produto (ex: arroz, leite, café)..."
            placeholderTextColor="#64748b"
            className="flex-1 text-white text-xs py-2.5 ml-2"
          />
        </View>
        <TouchableOpacity
          onPress={() => runSearch(query)}
          className="bg-emerald-500 px-3.5 py-2.5 rounded-xl"
        >
          <Text className="text-slate-950 text-xs font-bold">Buscar</Text>
        </TouchableOpacity>
      </View>

      {/* Lista de produtos encontrados */}
      {searching ? (
        <ActivityIndicator size="small" color="#10b981" className="py-4" />
      ) : (
        <ScrollView horizontal showsHorizontalScrollIndicator={false} className="mb-4">
          <View className="flex-row gap-2">
            {products.map((p) => {
              const active = selected?.id === p.id;
              return (
                <TouchableOpacity
                  key={p.id}
                  onPress={() => handleSelectProduct(p)}
                  className={`px-3 py-2 rounded-xl border ${
                    active
                      ? 'bg-emerald-500/20 border-emerald-500'
                      : 'bg-dark-800 border-dark-700'
                  }`}
                >
                  <Text className={`text-xs font-semibold ${active ? 'text-emerald-300' : 'text-slate-200'}`}>
                    {p.name}
                  </Text>
                  <Text className="text-slate-400 text-[10px]">
                    {p.category || 'Geral'} • {p.base_unit}
                  </Text>
                </TouchableOpacity>
              );
            })}
          </View>
        </ScrollView>
      )}

      {/* Comparativo / Card de Oportunidade */}
      {loadingDetails ? (
        <ActivityIndicator size="large" color="#10b981" className="py-12" />
      ) : comparison ? (
        <>
          <View className="bg-dark-800 border border-emerald-500/30 rounded-2xl p-4 mb-4">
            <View className="flex-row items-center justify-between mb-2">
              <View className="flex-row items-center flex-1 mr-2">
                <TrendingDown size={16} color="#10b981" />
                <Text className="text-white font-bold text-base ml-2" numberOfLines={2}>
                  {comparison.product_name}
                </Text>
              </View>
              {comparison.max_savings_percentage > 0 && (
                <View className="bg-emerald-500/20 px-2 py-0.5 rounded-full">
                  <Text className="text-emerald-300 text-[11px] font-bold">
                    -{comparison.max_savings_percentage.toFixed(0)}%
                  </Text>
                </View>
              )}
            </View>

            <View className="flex-row gap-2 my-2">
              <View className="flex-1 bg-dark-900 border border-dark-700 rounded-xl p-2.5">
                <Text className="text-slate-400 text-[10px]">Menor preço</Text>
                <Text className="text-emerald-400 font-bold text-sm font-mono mt-0.5">
                  {formatBRL(comparison.lowest_price_per_unit)}/{comparison.base_unit}
                </Text>
              </View>
              <View className="flex-1 bg-dark-900 border border-dark-700 rounded-xl p-2.5">
                <Text className="text-slate-400 text-[10px]">Média</Text>
                <Text className="text-white font-bold text-sm font-mono mt-0.5">
                  {formatBRL(comparison.average_price_per_unit)}/{comparison.base_unit}
                </Text>
              </View>
              <View className="flex-1 bg-dark-900 border border-dark-700 rounded-xl p-2.5">
                <Text className="text-slate-400 text-[10px]">Maior</Text>
                <Text className="text-rose-400 font-bold text-sm font-mono mt-0.5">
                  {formatBRL(comparison.highest_price_per_unit)}/{comparison.base_unit}
                </Text>
              </View>
            </View>

            <View className="flex-row items-center justify-between border-t border-dark-700/80 pt-2.5 mt-1">
              <View className="flex-row items-center flex-1 mr-2">
                <StoreIcon size={13} color="#10b981" />
                <Text className="text-slate-200 text-xs font-medium ml-1.5" numberOfLines={1}>
                  Mais barato: {comparison.cheapest_store_name || 'N/A'}
                </Text>
              </View>
              {comparison.best_month_period ? (
                <Text className="text-slate-400 text-[11px]">{comparison.best_month_period}</Text>
              ) : null}
            </View>
          </View>

          {/* Oscilação por semana do mês */}
          {oscillation && oscillation.periods.length > 0 && (
            <View className="bg-dark-800 border border-dark-700 rounded-2xl p-4 mb-4">
              <Text className="text-slate-400 text-xs font-semibold uppercase tracking-wider mb-2.5">
                Oscilação Média no Mês
              </Text>
              {oscillation.periods.map((pm, idx) => (
                <View key={idx} className="flex-row items-center justify-between py-1.5 border-b border-dark-700/50 last:border-b-0">
                  <Text className="text-slate-300 text-xs">{pm.period_label}</Text>
                  <Text className="text-emerald-400 font-mono font-bold text-xs">
                    {formatBRL(pm.average_price)}/{oscillation.base_unit} ({pm.total_count}x)
                  </Text>
                </View>
              ))}
            </View>
          )}

          {/* Histórico recente */}
          <View className="mb-8">
            <Text className="text-slate-400 text-xs font-semibold uppercase tracking-wider mb-2">
              Compras Recentes do Produto
            </Text>
            {comparison.recent_purchases.map((rp, idx) => (
              <View
                key={`${rp.purchase_id}_${idx}`}
                className="bg-dark-800 border border-dark-700 rounded-xl p-3 mb-2 flex-row items-center justify-between"
              >
                <View className="flex-1 mr-2">
                  <Text className="text-white text-xs font-semibold" numberOfLines={1}>
                    {rp.store_name}
                  </Text>
                  <Text className="text-slate-400 text-[11px] mt-0.5" numberOfLines={1}>
                    {rp.raw_description} ({rp.package_info})
                  </Text>
                  <View className="flex-row items-center mt-0.5">
                    <Calendar size={10} color="#64748b" />
                    <Text className="text-slate-500 text-[10px] ml-1">
                      {formatDateBR(rp.purchased_at)} • {rp.buyer_name}
                    </Text>
                  </View>
                </View>
                <View className="items-end">
                  <Text className="text-emerald-400 font-bold text-xs font-mono">
                    {formatBRL(rp.normalized_price)}/{comparison.base_unit}
                  </Text>
                  <Text className="text-slate-400 text-[10px]">
                    Pago: {formatBRL(rp.total_price)}
                  </Text>
                </View>
              </View>
            ))}
          </View>
        </>
      ) : (
        <View className="bg-dark-800 border border-dark-700 rounded-2xl p-8 items-center">
          <Search size={32} color="#64748b" />
          <Text className="text-slate-300 text-sm font-semibold mt-2">
            Selecione um produto acima
          </Text>
          <Text className="text-slate-500 text-xs text-center mt-1">
            Compare o menor preço normalizado entre mercados e veja o melhor período do mês.
          </Text>
        </View>
      )}
    </ScrollView>
  );
}
