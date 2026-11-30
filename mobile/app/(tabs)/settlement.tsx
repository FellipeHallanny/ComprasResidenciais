import { useState, useEffect, useCallback } from 'react';
import { View, Text, ScrollView, TouchableOpacity, RefreshControl, ActivityIndicator, Alert } from 'react-native';
import { Wallet, ArrowRight, Copy, Users } from 'lucide-react-native';
import { api } from '../../services/api';
import type { HouseholdBalanceView } from '../../types';

export default function SettlementScreen() {
  const [balanceData, setBalanceData] = useState<HouseholdBalanceView | null>(null);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);

  const formatBRL = (val: number | undefined | null) => {
    const num = val ?? 0;
    return new Intl.NumberFormat('pt-BR', { style: 'currency', currency: 'BRL' }).format(num);
  };

  const loadData = useCallback(async () => {
    try {
      const data = await api.getHouseholdBalance();
      setBalanceData(data);
    } catch (err: any) {
      console.log('[Settlement Load Error]', err.message);
    } finally {
      setLoading(false);
      setRefreshing(false);
    }
  }, []);

  useEffect(() => {
    loadData();
  }, [loadData]);

  const onRefresh = () => {
    setRefreshing(true);
    loadData();
  };

  return (
    <ScrollView
      className="flex-1 bg-dark-900 px-4 pt-3"
      refreshControl={<RefreshControl refreshing={refreshing} onRefresh={onRefresh} tintColor="#10b981" />}
    >
      <View className="mb-3">
        <Text className="text-xl font-bold text-white">Rateio Doméstico (Pix)</Text>
        <Text className="text-slate-400 text-xs">
          Divisão proporcional aos pesos de consumo de cada morador
        </Text>
      </View>

      {loading ? (
        <ActivityIndicator size="small" color="#10b981" className="py-12" />
      ) : (
        <>
          {/* Card Resumo do Rateio */}
          <View className="bg-dark-800 border border-dark-700 rounded-2xl p-4 mb-4">
            <View className="flex-row items-center justify-between">
              <View>
                <Text className="text-slate-400 text-xs font-semibold uppercase">Total Compartilhado</Text>
                <Text className="text-2xl font-bold text-white mt-0.5">
                  {formatBRL(balanceData?.total_shared_spent)}
                </Text>
              </View>
              <View className="w-10 h-10 rounded-xl bg-emerald-500/10 border border-emerald-500/20 items-center justify-center">
                <Wallet size={20} color="#10b981" />
              </View>
            </View>
          </View>

          {/* Saldos dos Moradores */}
          <View className="mb-4">
            <Text className="text-xs font-semibold text-slate-400 uppercase tracking-wider mb-2">
              Saldos Individuais
            </Text>

            {!balanceData?.user_balances || balanceData.user_balances.length === 0 ? (
              <View className="bg-dark-800 border border-dark-700 rounded-xl p-4">
                <Text className="text-slate-400 text-xs">Nenhum saldo computado para este período.</Text>
              </View>
            ) : (
              balanceData.user_balances.map((u) => {
                const isCreditor = u.current_balance >= 0;
                return (
                  <View
                    key={u.user_id}
                    className="bg-dark-800 border border-dark-700 rounded-xl p-3.5 mb-2.5 flex-row items-center justify-between"
                  >
                    <View className="flex-1 mr-2">
                      <Text className="text-white font-semibold text-sm">{u.user_name}</Text>
                      <Text className="text-slate-400 text-xs mt-0.5">
                        Pago: {formatBRL(u.total_paid)} • Cota: {formatBRL(u.fair_share)} ({u.share_percentage.toFixed(0)}%)
                      </Text>
                    </View>

                    <View className="items-end">
                      <Text
                        className={`font-bold text-sm font-mono ${
                          isCreditor ? 'text-emerald-400' : 'text-rose-400'
                        }`}
                      >
                        {isCreditor ? '+' : ''}{formatBRL(u.current_balance)}
                      </Text>
                      <Text className="text-slate-500 text-[10px] uppercase font-semibold mt-0.5">
                        {isCreditor ? 'A Receber' : 'A Pagar'}
                      </Text>
                    </View>
                  </View>
                );
              })
            )}
          </View>

          {/* Transferências PIX Sugeridas */}
          <View className="mb-8">
            <Text className="text-xs font-semibold text-slate-400 uppercase tracking-wider mb-2">
              Acertos Pix Sugeridos
            </Text>

            {!balanceData?.suggested_transfers || balanceData.suggested_transfers.length === 0 ? (
              <View className="bg-dark-800 border border-dark-700 rounded-xl p-4">
                <Text className="text-slate-400 text-xs">
                  Sem transferências pendentes. As contas da casa estão perfeitamente equilibradas!
                </Text>
              </View>
            ) : (
              balanceData.suggested_transfers.map((st, idx) => (
                <View
                  key={idx}
                  className="bg-dark-800 border border-emerald-500/20 rounded-xl p-4 mb-3"
                >
                  <View className="flex-row items-center justify-between mb-2">
                    <Text className="text-slate-200 font-semibold text-sm">{st.from_user_name}</Text>
                    <ArrowRight size={15} color="#10b981" />
                    <Text className="text-slate-200 font-semibold text-sm">{st.to_user_name}</Text>
                  </View>

                  <View className="flex-row items-center justify-between border-t border-dark-700/80 pt-3 mt-1">
                    <Text className="text-xl font-bold text-emerald-400 font-mono">
                      {formatBRL(st.amount)}
                    </Text>

                    {st.pix_payload ? (
                      <TouchableOpacity
                        onPress={() => Alert.alert('Pix Copia e Cola', st.pix_payload)}
                        className="bg-emerald-500/20 border border-emerald-500/30 px-3 py-1.5 rounded-lg flex-row items-center"
                      >
                        <Copy size={13} color="#10b981" className="mr-1.5" />
                        <Text className="text-emerald-300 text-xs font-semibold">Copiar Pix</Text>
                      </TouchableOpacity>
                    ) : (
                      <Text className="text-slate-500 text-xs">Chave Pix não registrada</Text>
                    )}
                  </View>
                </View>
              ))
            )}
          </View>
        </>
      )}
    </ScrollView>
  );
}
