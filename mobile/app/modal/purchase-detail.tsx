import { useState, useEffect } from 'react';
import {
  View,
  Text,
  ScrollView,
  TouchableOpacity,
  ActivityIndicator,
  Alert,
  Switch,
} from 'react-native';
import { useLocalSearchParams, useRouter } from 'expo-router';
import { Calendar, Store as StoreIcon, User as UserIcon, Trash2, AlertCircle } from 'lucide-react-native';
import { api } from '../../services/api';
import { formatBRL, formatDateBR } from '../../services/format';
import { useAuth } from '../../contexts/auth';
import type { Purchase, Store, User } from '../../types';

export default function PurchaseDetailModal() {
  const { id } = useLocalSearchParams<{ id?: string }>();
  const router = useRouter();
  const { isAdmin } = useAuth();

  const [purchase, setPurchase] = useState<Purchase | null>(null);
  const [users, setUsers] = useState<User[]>([]);
  const [stores, setStores] = useState<Store[]>([]);
  const [loading, setLoading] = useState(true);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [updatingShared, setUpdatingShared] = useState(false);

  useEffect(() => {
    let active = true;
    async function load() {
      if (!id) {
        setErrorMsg('ID da compra não informado.');
        setLoading(false);
        return;
      }
      setLoading(true);
      try {
        const [pRes, uRes, sRes] = await Promise.all([
          api.getPurchase(id),
          api.getUsers(),
          api.getStores(),
        ]);
        if (!active) return;
        setPurchase(pRes);
        setUsers(uRes);
        setStores(sRes);
      } catch (err: unknown) {
        if (!active) return;
        setErrorMsg(err instanceof Error ? err.message : 'Falha ao carregar compra.');
      } finally {
        if (active) setLoading(false);
      }
    }
    load();
    return () => {
      active = false;
    };
  }, [id]);

  const handleToggleShared = async (next: boolean) => {
    if (!purchase) return;
    const prev = purchase.is_shared;
    setPurchase({ ...purchase, is_shared: next });
    setUpdatingShared(true);
    try {
      await api.updatePurchaseShared(purchase.id, next);
    } catch (err: unknown) {
      setPurchase({ ...purchase, is_shared: prev });
      Alert.alert('Erro', err instanceof Error ? err.message : 'Falha ao atualizar rateio.');
    } finally {
      setUpdatingShared(false);
    }
  };

  const handleDeletePurchase = () => {
    if (!purchase || !isAdmin) return;
    Alert.alert(
      'Excluir compra',
      `Deseja excluir permanentemente esta compra de ${formatBRL(purchase.total_amount)}?`,
      [
        { text: 'Cancelar', style: 'cancel' },
        {
          text: 'Excluir',
          style: 'destructive',
          onPress: async () => {
            try {
              await api.deletePurchase(purchase.id);
              router.back();
            } catch (err: unknown) {
              Alert.alert('Erro', err instanceof Error ? err.message : 'Falha ao excluir compra.');
            }
          },
        },
      ]
    );
  };

  const handleDeleteItem = (itemId: string, description: string) => {
    if (!purchase || !isAdmin) return;
    Alert.alert('Remover item', `Remover "${description}" desta compra?`, [
      { text: 'Cancelar', style: 'cancel' },
      {
        text: 'Remover',
        style: 'destructive',
        onPress: async () => {
          try {
            const res = await api.deletePurchaseItem(purchase.id, itemId);
            setPurchase(res.purchase);
          } catch (err: unknown) {
            Alert.alert('Erro', err instanceof Error ? err.message : 'Falha ao excluir item.');
          }
        },
      },
    ]);
  };

  if (loading) {
    return (
      <View className="flex-1 bg-dark-900 items-center justify-center">
        <ActivityIndicator size="large" color="#10b981" />
      </View>
    );
  }

  if (errorMsg || !purchase) {
    return (
      <View className="flex-1 bg-dark-900 items-center justify-center p-6">
        <AlertCircle size={36} color="#f43f5e" />
        <Text className="text-white font-bold text-base mt-3">Erro ao abrir compra</Text>
        <Text className="text-slate-400 text-xs text-center mt-1 mb-4">{errorMsg}</Text>
        <TouchableOpacity onPress={() => router.back()} className="bg-dark-800 px-5 py-2.5 rounded-xl">
          <Text className="text-white text-xs font-semibold">Voltar</Text>
        </TouchableOpacity>
      </View>
    );
  }

  const storeName =
    purchase.store?.name || stores.find((s) => s.id === purchase.store_id)?.name || 'Estabelecimento';
  const buyerName =
    purchase.user?.name || users.find((u) => u.id === purchase.user_id)?.name || 'Não atribuído';

  return (
    <ScrollView className="flex-1 bg-dark-900 px-4 pt-3">
      {/* Resumo principal */}
      <View className="bg-dark-800 border border-dark-700 rounded-2xl p-4 mb-3">
        <View className="flex-row items-center justify-between mb-2">
          <View className="flex-row items-center flex-1 mr-2">
            <StoreIcon size={16} color="#10b981" />
            <Text className="text-white font-bold text-base ml-2" numberOfLines={1}>
              {storeName}
            </Text>
          </View>
          <View className="bg-dark-700 px-2 py-0.5 rounded">
            <Text className="text-slate-300 text-[10px] font-bold uppercase">{purchase.origin}</Text>
          </View>
        </View>

        <Text className="text-emerald-400 text-2xl font-bold font-mono mb-3">
          {formatBRL(purchase.total_amount)}
        </Text>

        <View className="flex-row items-center justify-between border-t border-dark-700 pt-2.5">
          <View className="flex-row items-center">
            <Calendar size={13} color="#94a3b8" />
            <Text className="text-slate-300 text-xs ml-1.5">{formatDateBR(purchase.purchased_at)}</Text>
          </View>
          <View className="flex-row items-center">
            <UserIcon size={13} color="#94a3b8" />
            <Text className="text-slate-300 text-xs ml-1.5">{buyerName}</Text>
          </View>
        </View>

        {(purchase.discount ?? 0) > 0 && (
          <Text className="text-amber-400 text-xs mt-2">
            Desconto aplicado na nota: {formatBRL(purchase.discount)}
          </Text>
        )}
      </View>

      {/* Flag de rateio compartilhado */}
      <View className="bg-dark-800 border border-dark-700 rounded-xl p-3.5 mb-4 flex-row items-center justify-between">
        <View className="flex-1 mr-3">
          <Text className="text-white text-xs font-semibold">Entra no rateio da casa</Text>
          <Text className="text-slate-400 text-[11px]">
            Alternar atualiza o cálculo do Racha da Casa imediatamente
          </Text>
        </View>
        <Switch
          value={purchase.is_shared !== false}
          onValueChange={handleToggleShared}
          disabled={updatingShared}
          trackColor={{ false: '#334155', true: '#10b981' }}
          thumbColor="#ffffff"
        />
      </View>

      {/* Itens da compra */}
      <View className="mb-5">
        <Text className="text-slate-400 text-xs font-semibold uppercase tracking-wider mb-2">
          Itens da Nota ({purchase.items?.length ?? 0})
        </Text>

        {(purchase.items || []).map((item, idx) => (
          <View
            key={item.id || String(idx)}
            className="bg-dark-800 border border-dark-700 rounded-xl p-3 mb-2 flex-row items-center justify-between"
          >
            <View className="flex-1 mr-2">
              <Text className="text-white text-xs font-semibold">{item.raw_description}</Text>
              <Text className="text-slate-400 text-[11px] mt-0.5">
                {item.quantity}x {item.package_size} {item.package_unit}
                {item.normalized_price && item.normalized_price > 0
                  ? ` • ${formatBRL(item.normalized_price)}/base`
                  : ''}
              </Text>
            </View>

            <View className="flex-row items-center">
              <Text className="text-emerald-400 text-xs font-bold font-mono mr-2">
                {formatBRL(item.total_price)}
              </Text>
              {isAdmin && item.id && (
                <TouchableOpacity
                  onPress={() => handleDeleteItem(item.id!, item.raw_description)}
                  className="p-1.5"
                >
                  <Trash2 size={14} color="#f43f5e" />
                </TouchableOpacity>
              )}
            </View>
          </View>
        ))}
      </View>

      {isAdmin && (
        <TouchableOpacity
          onPress={handleDeletePurchase}
          className="bg-rose-500/15 border border-rose-500/40 py-3 rounded-xl flex-row items-center justify-center mb-10"
        >
          <Trash2 size={15} color="#fb7185" />
          <Text className="text-rose-300 text-xs font-bold ml-2">Excluir Compra (Admin)</Text>
        </TouchableOpacity>
      )}
    </ScrollView>
  );
}
