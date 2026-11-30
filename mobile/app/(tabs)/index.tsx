import { useState, useEffect, useCallback } from 'react';
import {
  View,
  Text,
  ScrollView,
  TouchableOpacity,
  RefreshControl,
  ActivityIndicator,
  TextInput,
  Alert,
} from 'react-native';
import { useRouter } from 'expo-router';
import {
  Mic,
  ArrowUpRight,
  Store as StoreIcon,
  Calendar,
  Wallet,
  ShoppingBag,
  Lock,
  Server,
  LogOut,
  RefreshCw,
  Users,
} from 'lucide-react-native';
import { api, getBaseUrl } from '../../services/api';
import { storage } from '../../services/storage';
import type { GlobalSummaryView, Purchase, Store, User } from '../../types';

export default function HomeScreen() {
  const router = useRouter();

  // Estados dos Dados Globais (espelhando a arquitetura de App.svelte)
  const [summary, setSummary] = useState<GlobalSummaryView | null>(null);
  const [purchases, setPurchases] = useState<Purchase[]>([]);
  const [stores, setStores] = useState<Store[]>([]);
  const [users, setUsers] = useState<User[]>([]);

  // Estados de Interface e Conexão
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [apiUrl, setApiUrl] = useState('');
  const [isAuthenticated, setIsAuthenticated] = useState(false);
  const [authError, setAuthError] = useState(false);
  const [connectionError, setConnectionError] = useState<string | null>(null);

  // Formulário de Login
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [isLoggingIn, setIsLoggingIn] = useState(false);

  const formatBRL = (val: number | undefined | null) => {
    const num = val ?? 0;
    return new Intl.NumberFormat('pt-BR', { style: 'currency', currency: 'BRL' }).format(num);
  };

  const getStoreName = (storeId: string, purchaseStore?: Store): string => {
    if (purchaseStore?.name) return purchaseStore.name;
    const found = stores.find((s) => s.id === storeId);
    return found?.name || 'Estabelecimento Comercial';
  };

  const getUserName = (userId: string, purchaseUser?: User): string => {
    if (purchaseUser?.name) return purchaseUser.name;
    const found = users.find((u) => u.id === userId);
    return found?.name || 'Morador';
  };

  const loadData = useCallback(async () => {
    setLoading(true);
    setConnectionError(null);

    try {
      const url = await getBaseUrl();
      setApiUrl(url);

      const token = await storage.getToken();
      if (!token) {
        setIsAuthenticated(false);
        setAuthError(true);
        setLoading(false);
        return;
      }

      // Carregamento paralelo idêntico ao loadInitialData do Svelte
      const [sumRes, usersRes, storesRes, purchasesRes] = await Promise.all([
        api.getSummary().catch((e) => {
          if (e.message === '401') throw e;
          return null;
        }),
        api.getUsers().catch(() => []),
        api.getStores().catch(() => []),
        api.getPurchases(50).catch(() => []),
      ]);

      setSummary(sumRes);
      setUsers(usersRes);
      setStores(storesRes);
      setPurchases(purchasesRes);
      setIsAuthenticated(true);
      setAuthError(false);
    } catch (err: any) {
      if (err.message === '401') {
        setIsAuthenticated(false);
        setAuthError(true);
      } else {
        setConnectionError(err.message || 'Falha de comunicação com o servidor.');
      }
    } finally {
      setLoading(false);
      setRefreshing(false);
    }
  }, []);

  useEffect(() => {
    loadData();
  }, [loadData]);

  const handleLogin = async () => {
    if (!email.trim() || !password) {
      Alert.alert('Atenção', 'Informe seu e-mail e senha cadastrados no Pechincha.');
      return;
    }
    setIsLoggingIn(true);
    try {
      await api.login(email.trim(), password);
      setIsAuthenticated(true);
      setAuthError(false);
      await loadData();
    } catch (err: any) {
      Alert.alert('Erro ao autenticar', err.message || 'Credenciais inválidas.');
    } finally {
      setIsLoggingIn(false);
    }
  };

  const handleLogout = async () => {
    await api.logout();
    setIsAuthenticated(false);
    setAuthError(true);
    setSummary(null);
    setPurchases([]);
    setStores([]);
    setUsers([]);
  };

  const onRefresh = () => {
    setRefreshing(true);
    loadData();
  };

  return (
    <View className="flex-1 bg-dark-900">
      <ScrollView
        className="flex-1 px-4 pt-3"
        refreshControl={<RefreshControl refreshing={refreshing} onRefresh={onRefresh} tintColor="#10b981" />}
      >
        {/* Barra de Status do Servidor */}
        <View className="flex-row items-center justify-between bg-dark-800/80 border border-dark-700/60 rounded-xl px-3 py-2 mb-3">
          <View className="flex-row items-center flex-1 mr-2">
            <Server size={14} color="#10b981" />
            <Text className="text-slate-400 text-xs ml-2 font-mono" numberOfLines={1}>
              {apiUrl || 'Carregando URL...'}
            </Text>
          </View>
          {isAuthenticated && (
            <TouchableOpacity onPress={handleLogout} className="flex-row items-center py-0.5 px-2 bg-dark-700/50 rounded-lg">
              <LogOut size={12} color="#f43f5e" />
              <Text className="text-rose-400 text-xs ml-1 font-medium">Sair</Text>
            </TouchableOpacity>
          )}
        </View>

        {/* Notificação de Erro de Conexão */}
        {connectionError && (
          <View className="bg-rose-500/10 border border-rose-500/30 rounded-2xl p-4 mb-4">
            <Text className="text-rose-400 font-bold text-sm mb-1">Aviso de Conectividade</Text>
            <Text className="text-slate-300 text-xs mb-3">{connectionError}</Text>
            <TouchableOpacity
              onPress={loadData}
              className="bg-rose-500/20 py-2 px-3 rounded-lg flex-row items-center justify-center self-start"
            >
              <RefreshCw size={13} color="#f43f5e" className="mr-1.5" />
              <Text className="text-rose-300 text-xs font-semibold">Tentar Conectar Novamente</Text>
            </TouchableOpacity>
          </View>
        )}

        {/* Bloco de Login se Desautenticado */}
        {!isAuthenticated && authError && (
          <View className="bg-dark-800 border border-emerald-500/30 rounded-2xl p-5 mb-5 shadow-lg">
            <View className="flex-row items-center mb-3">
              <View className="bg-emerald-500/20 p-2.5 rounded-xl mr-3">
                <Lock size={20} color="#10b981" />
              </View>
              <View className="flex-1">
                <Text className="text-white font-bold text-base">Identificação Necessária</Text>
                <Text className="text-slate-400 text-xs">
                  Entre com suas credenciais do Pechincha para acessar os dados do lar
                </Text>
              </View>
            </View>

            <TextInput
              value={email}
              onChangeText={setEmail}
              placeholder="E-mail de morador"
              placeholderTextColor="#64748b"
              autoCapitalize="none"
              keyboardType="email-address"
              className="bg-dark-900 border border-dark-700 text-white rounded-xl px-4 py-3 text-sm mb-2.5"
            />

            <TextInput
              value={password}
              onChangeText={setPassword}
              placeholder="Senha de acesso"
              placeholderTextColor="#64748b"
              secureTextEntry
              className="bg-dark-900 border border-dark-700 text-white rounded-xl px-4 py-3 text-sm mb-4"
            />

            <TouchableOpacity
              onPress={handleLogin}
              disabled={isLoggingIn}
              className="bg-emerald-500 py-3.5 rounded-xl items-center justify-center flex-row shadow-sm"
            >
              {isLoggingIn ? (
                <ActivityIndicator size="small" color="#ffffff" />
              ) : (
                <Text className="text-white font-bold text-sm">Entrar na Residência</Text>
              )}
            </TouchableOpacity>
          </View>
        )}

        {/* Card 1: Gasto Mensal e Total de Compras (idêntico a GlobalSummary.svelte) */}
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
          <Text className="text-slate-500 text-xs mb-4">Compras da casa no período atual</Text>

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
                Lojas cadastradas:{' '}
                <Text className="text-white font-semibold">{stores.length}</Text>
              </Text>
            </View>
          </View>
        </View>

        {/* Card 2: Principais Estabelecimentos (Top Stores) */}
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

        {/* Ação de Voz com Gemini */}
        <TouchableOpacity
          onPress={() => router.push('/modal/voice')}
          className="flex-row items-center justify-between bg-emerald-600/20 border border-emerald-500/30 rounded-2xl p-4 mb-5"
        >
          <View className="flex-row items-center flex-1 pr-3">
            <View className="bg-emerald-500 w-10 h-10 rounded-full items-center justify-center mr-3 shadow-md">
              <Mic size={20} color="#ffffff" />
            </View>
            <View>
              <Text className="text-white font-semibold text-sm">Registrar Compra por Voz</Text>
              <Text className="text-slate-400 text-xs">O Gemini extrai itens e cadastra no Pechincha</Text>
            </View>
          </View>
          <ArrowUpRight size={18} color="#10b981" />
        </TouchableOpacity>

        {/* Lista de Compras Recentes */}
        <View className="mb-8">
          <View className="flex-row items-center justify-between mb-3">
            <Text className="text-base font-bold text-white">Compras Recentes</Text>
            <Text className="text-slate-400 text-xs">{purchases.length} no total</Text>
          </View>

          {loading ? (
            <ActivityIndicator size="small" color="#10b981" className="py-8" />
          ) : purchases.length === 0 ? (
            <View className="bg-dark-800 border border-dark-700 rounded-xl p-6 items-center justify-center">
              <StoreIcon size={32} color="#64748b" className="mb-2" />
              <Text className="text-slate-400 text-center text-xs">
                Nenhuma compra encontrada.{'\n'}Use o leitor NFC-e ou microfone para registrar!
              </Text>
            </View>
          ) : (
            purchases.slice(0, 8).map((purchase) => {
              const storeName = getStoreName(purchase.store_id, purchase.store);
              const buyerName = getUserName(purchase.user_id, purchase.user);
              const dateStr = purchase.purchased_at
                ? new Date(purchase.purchased_at).toLocaleDateString('pt-BR')
                : 'Data não informada';

              return (
                <View
                  key={purchase.id}
                  className="bg-dark-800 border border-dark-700/80 rounded-xl p-3.5 mb-2.5 flex-row items-center justify-between"
                >
                  <View className="flex-1 mr-3">
                    <Text className="text-white font-semibold text-sm" numberOfLines={1}>
                      {storeName}
                    </Text>
                    <View className="flex-row items-center mt-1">
                      <Calendar size={11} color="#94a3b8" />
                      <Text className="text-slate-400 text-[11px] ml-1">{dateStr}</Text>
                      <Text className="text-slate-600 mx-1.5">•</Text>
                      <Text className="text-slate-400 text-[11px]">{buyerName}</Text>
                      {purchase.items && purchase.items.length > 0 && (
                        <>
                          <Text className="text-slate-600 mx-1.5">•</Text>
                          <Text className="text-slate-400 text-[11px]">{purchase.items.length} itens</Text>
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
                </View>
              );
            })
          )}
        </View>
      </ScrollView>
    </View>
  );
}
