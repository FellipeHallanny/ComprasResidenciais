import { useState, useCallback, useMemo } from 'react';
import {
  View,
  Text,
  ScrollView,
  TouchableOpacity,
  RefreshControl,
  ActivityIndicator,
} from 'react-native';
import { useRouter, useFocusEffect } from 'expo-router';
import {
  Mic,
  Store as StoreIcon,
  Calendar,
  Wallet,
  ShoppingBag,
  Server,
  LogOut,
  RefreshCw,
  Users,
  Clock,
  Plus,
  Search,
  Building2,
} from 'lucide-react-native';
import { api } from '../../services/api';
import { formatBRL, formatDateBR } from '../../services/format';
import { useAuth } from '../../contexts/auth';
import { ServerUrlModal } from '../../components/ServerUrlModal';
import type { GlobalSummaryView, Purchase, Store, User } from '../../types';

type PurchaseFilter = 'ALL' | 'CONFIRMED' | 'DRAFT';

export default function HomeScreen() {
  const router = useRouter();
  const { apiUrl, user: currentUser, logout } = useAuth();

  const [summary, setSummary] = useState<GlobalSummaryView | null>(null);
  const [purchases, setPurchases] = useState<Purchase[]>([]);
  const [stores, setStores] = useState<Store[]>([]);
  const [users, setUsers] = useState<User[]>([]);

  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [connectionError, setConnectionError] = useState<string | null>(null);
  const [serverModalOpen, setServerModalOpen] = useState(false);
  const [purchaseFilter, setPurchaseFilter] = useState<PurchaseFilter>('ALL');

  const getStoreName = (storeId: string, purchaseStore?: Store): string => {
    if (purchaseStore?.name) return purchaseStore.name;
    const found = stores.find((s) => s.id === storeId);
    return found?.name || 'Estabelecimento Comercial';
  };

  const getUserName = (userId: string, purchaseUser?: User): string => {
    if (purchaseUser?.name) return purchaseUser.name;
    const found = users.find((u) => u.id === userId);
    return found?.name || 'Não atribuído';
  };

  const loadData = useCallback(async (isPullRefresh = false) => {
    if (!isPullRefresh) {
      setLoading(true);
    }
    setConnectionError(null);

    try {
      const [sumRes, usersRes, storesRes, purchasesRes] = await Promise.all([
        api.getSummary(),
        api.getUsers(),
        api.getStores(),
        api.getPurchases(50),
      ]);

      setSummary(sumRes);
      setUsers(usersRes);
      setStores(storesRes);
      setPurchases(purchasesRes);
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : 'Falha de comunicação com o servidor.';
      setConnectionError(msg);
    } finally {
      setLoading(false);
      setRefreshing(false);
    }
  }, []);

  useFocusEffect(
    useCallback(() => {
      loadData();
    }, [loadData])
  );

  const onRefresh = () => {
    setRefreshing(true);
    loadData(true);
  };

  const filteredPurchases = useMemo(() => {
    if (purchaseFilter === 'ALL') return purchases;
    return purchases.filter((p) => p.status === purchaseFilter);
  }, [purchases, purchaseFilter]);

  const draftCount = useMemo(
    () => purchases.filter((p) => p.status === 'DRAFT').length,
    [purchases]
  );

  return (
    <View className="flex-1 bg-dark-900">
      <ScrollView
        className="flex-1 px-4 pt-3"
        refreshControl={<RefreshControl refreshing={refreshing} onRefresh={onRefresh} tintColor="#10b981" />}
      >
        {/* Barra de Status do Servidor + Usuário + Sair */}
        <View className="flex-row items-center justify-between bg-dark-800/80 border border-dark-700/60 rounded-xl px-3 py-2 mb-3">
          <TouchableOpacity
            onPress={() => setServerModalOpen(true)}
            className="flex-row items-center flex-1 mr-2"
            accessibilityLabel="Alterar endereço do servidor"
          >
            <Server size={14} color="#10b981" />
            <Text className="text-slate-400 text-xs ml-2 font-mono" numberOfLines={1}>
              {apiUrl || 'Configurar servidor'}
            </Text>
          </TouchableOpacity>

          <View className="flex-row items-center gap-2">
            {currentUser?.name && (
              <Text className="text-slate-300 text-xs font-medium max-w-[90px]" numberOfLines={1}>
                {currentUser.name}
              </Text>
            )}
            <TouchableOpacity
              onPress={logout}
              className="flex-row items-center py-0.5 px-2 bg-dark-700/50 rounded-lg"
            >
              <LogOut size={12} color="#f43f5e" />
              <Text className="text-rose-400 text-xs ml-1 font-medium">Sair</Text>
            </TouchableOpacity>
          </View>
        </View>

        {/* Notificação de Erro de Conexão */}
        {connectionError && (
          <View className="bg-rose-500/10 border border-rose-500/30 rounded-2xl p-4 mb-4">
            <Text className="text-rose-400 font-bold text-sm mb-1">Aviso de Conectividade</Text>
            <Text className="text-slate-300 text-xs mb-3">{connectionError}</Text>
            <View className="flex-row items-center gap-2">
              <TouchableOpacity
                onPress={() => loadData()}
                className="bg-rose-500/20 py-2 px-3 rounded-lg flex-row items-center justify-center"
              >
                <RefreshCw size={13} color="#f43f5e" />
                <Text className="text-rose-300 text-xs font-semibold ml-1.5">Tentar Novamente</Text>
              </TouchableOpacity>
              <TouchableOpacity
                onPress={() => setServerModalOpen(true)}
                className="bg-dark-800 border border-dark-700 py-2 px-3 rounded-lg"
              >
                <Text className="text-slate-300 text-xs font-semibold">Alterar URL</Text>
              </TouchableOpacity>
            </View>
          </View>
        )}

        {/* Atalhos Rápidos (Paridade com o Header do Front) */}
        <View className="flex-row gap-2 mb-4">
          <TouchableOpacity
            onPress={() => router.push('/modal/new-purchase')}
            className="flex-1 bg-emerald-500 rounded-xl py-2.5 px-2 items-center justify-center"
          >
            <Plus size={16} color="#ffffff" />
            <Text className="text-white text-[10px] font-bold mt-1">Manual</Text>
          </TouchableOpacity>

          <TouchableOpacity
            onPress={() => router.push('/modal/voice')}
            className="flex-1 bg-dark-800 border border-emerald-500/30 rounded-xl py-2.5 px-2 items-center justify-center"
          >
            <Mic size={16} color="#10b981" />
            <Text className="text-emerald-300 text-[10px] font-bold mt-1">Voz IA</Text>
          </TouchableOpacity>

          <TouchableOpacity
            onPress={() => router.push('/modal/price-search')}
            className="flex-1 bg-dark-800 border border-dark-700 rounded-xl py-2.5 px-2 items-center justify-center"
          >
            <Search size={16} color="#10b981" />
            <Text className="text-slate-200 text-[10px] font-bold mt-1">Preços</Text>
          </TouchableOpacity>

          <TouchableOpacity
            onPress={() => router.push({ pathname: '/modal/manage-household', params: { tab: 'stores' } })}
            className="flex-1 bg-dark-800 border border-dark-700 rounded-xl py-2.5 px-2 items-center justify-center"
          >
            <Building2 size={16} color="#94a3b8" />
            <Text className="text-slate-200 text-[10px] font-bold mt-1">Lojas/Casa</Text>
          </TouchableOpacity>
        </View>

        {/* Card 1: Gasto Mensal e Total de Compras */}
        <View className="bg-dark-800 border border-dark-700 rounded-2xl p-5 mb-4 shadow-sm">
          <View className="flex-row items-center justify-between mb-2">
            <Text className="text-slate-400 text-xs font-semibold uppercase tracking-wider">Total no Mês</Text>
            <View className="w-8 h-8 rounded-lg bg-emerald-500/10 border border-emerald-500/20 items-center justify-center">
              <Wallet size={16} color="#10b981" />
            </View>
          </View>

          <Text className="text-3xl font-bold text-white mb-1">
            {formatBRL(summary?.current_month_total)}
          </Text>
          <Text className="text-slate-500 text-xs mb-4">Compras confirmadas da casa no período atual</Text>

          <View className="flex-row justify-between border-t border-dark-700/80 pt-3">
            <View className="flex-row items-center">
              <ShoppingBag size={14} color="#94a3b8" className="mr-1.5" />
              <Text className="text-slate-400 text-xs">
                Notas registradas:{' '}
                <Text className="text-white font-semibold">{summary?.total_purchases ?? 0}</Text>
              </Text>
            </View>
            <View className="flex-row items-center">
              <StoreIcon size={14} color="#94a3b8" className="mr-1.5" />
              <Text className="text-slate-400 text-xs">
                Lojas:{' '}
                <Text className="text-white font-semibold">{stores.length}</Text>
              </Text>
            </View>
          </View>
        </View>

        {/* Card 2: Principais Estabelecimentos */}
        {summary?.top_stores && summary.top_stores.length > 0 && (
          <View className="bg-dark-800 border border-dark-700 rounded-2xl p-4 mb-4">
            <Text className="text-slate-400 text-xs font-semibold uppercase tracking-wider mb-3">
              Onde o lar mais compra
            </Text>
            {summary.top_stores.slice(0, 3).map((st, idx) => (
              <View key={idx} className="mb-2.5 last:mb-0">
                <View className="flex-row justify-between items-center mb-1">
                  <Text className="text-slate-200 text-xs font-medium" numberOfLines={1}>
                    {st.store_name}
                  </Text>
                  <Text className="text-emerald-400 text-xs font-bold font-mono">
                    {formatBRL(st.total_spent)} ({st.percentage.toFixed(0)}%)
                  </Text>
                </View>
                <View className="h-1.5 bg-dark-900 rounded-full overflow-hidden">
                  <View
                    className="h-full bg-emerald-500 rounded-full"
                    style={{ width: `${Math.min(100, st.percentage)}%` }}
                  />
                </View>
              </View>
            ))}
          </View>
        )}

        {/* Card 3: Gastos por Morador */}
        {summary?.spending_by_user && Object.keys(summary.spending_by_user).length > 0 && (
          <View className="bg-dark-800 border border-dark-700 rounded-2xl p-4 mb-4">
            <View className="flex-row items-center mb-3">
              <Users size={14} color="#94a3b8" className="mr-1.5" />
              <Text className="text-slate-400 text-xs font-semibold uppercase tracking-wider">
                Gastos por Morador
              </Text>
            </View>
            <View className="flex-row flex-wrap gap-2">
              {Object.entries(summary.spending_by_user).map(([name, amount], idx) => (
                <View key={idx} className="bg-dark-900 border border-dark-700 px-3 py-2 rounded-xl flex-1 min-w-[120px]">
                  <Text className="text-slate-300 text-xs font-medium" numberOfLines={1}>{name}</Text>
                  <Text className="text-emerald-400 text-sm font-bold mt-0.5">{formatBRL(amount)}</Text>
                </View>
              ))}
            </View>
          </View>
        )}

        {/* Histórico de Compras com Filtros */}
        <View className="mb-8">
          <View className="flex-row items-center justify-between mb-2.5">
            <Text className="text-base font-bold text-white">Histórico de Compras</Text>
            <Text className="text-slate-400 text-xs">{filteredPurchases.length} exibidas</Text>
          </View>

          <View className="flex-row bg-dark-800 border border-dark-700 rounded-xl p-1 mb-3">
            {(
              [
                { key: 'ALL', label: `Todas (${purchases.length})` },
                { key: 'CONFIRMED', label: 'Confirmadas' },
                { key: 'DRAFT', label: `Rascunhos (${draftCount})` },
              ] as const
            ).map((tab) => (
              <TouchableOpacity
                key={tab.key}
                onPress={() => setPurchaseFilter(tab.key)}
                className={`flex-1 py-1.5 rounded-lg items-center ${
                  purchaseFilter === tab.key ? 'bg-emerald-500' : ''
                }`}
              >
                <Text
                  className={`text-[11px] font-bold ${
                    purchaseFilter === tab.key ? 'text-white' : 'text-slate-400'
                  }`}
                >
                  {tab.label}
                </Text>
              </TouchableOpacity>
            ))}
          </View>

          {loading ? (
            <ActivityIndicator size="small" color="#10b981" className="py-8" />
          ) : filteredPurchases.length === 0 ? (
            <View className="bg-dark-800 border border-dark-700 rounded-xl p-6 items-center justify-center">
              <StoreIcon size={32} color="#64748b" className="mb-2" />
              <Text className="text-slate-400 text-center text-xs">
                {connectionError
                  ? 'Não foi possível carregar as compras.'
                  : 'Nenhuma compra encontrada neste filtro.'}
              </Text>
            </View>
          ) : (
            filteredPurchases.map((purchase) => {
              const storeName = getStoreName(purchase.store_id, purchase.store);
              const buyerName = getUserName(purchase.user_id, purchase.user);
              const dateStr = formatDateBR(purchase.purchased_at);
              const isDraft = purchase.status === 'DRAFT';

              return (
                <TouchableOpacity
                  key={purchase.id}
                  onPress={() =>
                    router.push({
                      pathname: isDraft ? '/modal/confirm-purchase' : '/modal/purchase-detail',
                      params: { id: purchase.id },
                    })
                  }
                  className={`bg-dark-800 border rounded-xl p-3.5 mb-2.5 flex-row items-center justify-between ${
                    isDraft ? 'border-amber-500/40' : 'border-dark-700/80'
                  }`}
                >
                  <View className="flex-1 mr-3">
                    <View className="flex-row items-center gap-2">
                      <Text className="text-white font-semibold text-sm flex-shrink" numberOfLines={1}>
                        {storeName}
                      </Text>
                      {isDraft && (
                        <View className="flex-row items-center bg-amber-500/15 border border-amber-500/30 px-1.5 py-0.5 rounded">
                          <Clock size={10} color="#fbbf24" />
                          <Text className="text-amber-300 text-[9px] font-bold ml-1 uppercase">
                            Confirmar
                          </Text>
                        </View>
                      )}
                    </View>
                    <View className="flex-row items-center mt-1 flex-wrap">
                      <Calendar size={11} color="#94a3b8" />
                      <Text className="text-slate-400 text-[11px] ml-1">{dateStr}</Text>
                      <Text className="text-slate-600 mx-1.5">•</Text>
                      <Text className="text-slate-400 text-[11px]">{buyerName}</Text>
                      {purchase.is_shared === false && (
                        <>
                          <Text className="text-slate-600 mx-1.5">•</Text>
                          <Text className="text-slate-500 text-[10px]">Pessoal</Text>
                        </>
                      )}
                    </View>
                  </View>

                  <View className="items-end">
                    <Text className="text-emerald-400 font-bold text-sm">
                      {formatBRL(purchase.total_amount)}
                    </Text>
                    <View className="bg-dark-700 px-1.5 py-0.5 rounded mt-1">
                      <Text className="text-slate-300 text-[9px] font-medium uppercase tracking-wide">
                        {purchase.origin || 'MANUAL'}
                      </Text>
                    </View>
                  </View>
                </TouchableOpacity>
              );
            })
          )}
        </View>
      </ScrollView>

      <ServerUrlModal visible={serverModalOpen} onClose={() => setServerModalOpen(false)} />
    </View>
  );
}
