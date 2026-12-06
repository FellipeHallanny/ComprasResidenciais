import { useState, useEffect, useMemo } from 'react';
import {
  View,
  Text,
  ScrollView,
  TouchableOpacity,
  TextInput,
  ActivityIndicator,
  Alert,
  Switch,
} from 'react-native';
import { useLocalSearchParams, useRouter } from 'expo-router';
import { CheckCircle2, Trash2, Store as StoreIcon, User as UserIcon, Calendar, AlertCircle } from 'lucide-react-native';
import { api } from '../../services/api';
import { formatBRL, formatDateBR } from '../../services/format';
import { useAuth } from '../../contexts/auth';
import type { Purchase, PurchaseItem, Store, User } from '../../types';

const NIL_UUID = '00000000-0000-0000-0000-000000000000';

function parseDecimal(text: string): number {
  const n = parseFloat(text.replace(',', '.'));
  return Number.isFinite(n) && n >= 0 ? n : 0;
}

export default function ConfirmPurchaseModal() {
  const { id } = useLocalSearchParams<{ id?: string }>();
  const router = useRouter();
  const { user: currentUser } = useAuth();

  const [draft, setDraft] = useState<Purchase | null>(null);
  const [users, setUsers] = useState<User[]>([]);
  const [stores, setStores] = useState<Store[]>([]);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState<string | null>(null);

  const [selectedUserId, setSelectedUserId] = useState('');
  const [selectedStoreId, setSelectedStoreId] = useState('');
  const [isShared, setIsShared] = useState(true);
  const [discountText, setDiscountText] = useState('0');
  const [items, setItems] = useState<PurchaseItem[]>([]);
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    let active = true;
    async function load() {
      if (!id) {
        setLoadError('ID do rascunho não informado.');
        setLoading(false);
        return;
      }

      setLoading(true);
      setLoadError(null);
      try {
        const [purchaseRes, usersRes, storesRes] = await Promise.all([
          api.getPurchase(id),
          api.getUsers(),
          api.getStores(),
        ]);
        if (!active) return;

        setDraft(purchaseRes);
        setUsers(usersRes);
        setStores(storesRes);

        const initialUser =
          purchaseRes.user_id && purchaseRes.user_id !== NIL_UUID
            ? purchaseRes.user_id
            : currentUser?.id || usersRes[0]?.id || '';
        setSelectedUserId(initialUser);

        const initialStore =
          purchaseRes.store_id && purchaseRes.store_id !== NIL_UUID
            ? purchaseRes.store_id
            : storesRes[0]?.id || '';
        setSelectedStoreId(initialStore);

        setIsShared(purchaseRes.is_shared !== false);
        setDiscountText(String(purchaseRes.discount ?? 0));
        setItems(
          (purchaseRes.items || []).map((it) => ({
            ...it,
            quantity: Number(it.quantity) || 1,
            package_size: Number(it.package_size) || 1,
            package_unit: it.package_unit || 'un',
            total_price: Number(it.total_price) || 0,
            discount: Number(it.discount) || 0,
          }))
        );
      } catch (err: unknown) {
        if (!active) return;
        setLoadError(err instanceof Error ? err.message : 'Falha ao carregar rascunho da compra.');
      } finally {
        if (active) setLoading(false);
      }
    }

    load();
    return () => {
      active = false;
    };
  }, [id, currentUser?.id]);

  const computedTotal = useMemo(() => {
    const itemsNet = items.reduce((sum, it) => {
      const effective = Math.max(0, (Number(it.total_price) || 0) - Math.max(0, Number(it.discount) || 0));
      return sum + effective;
    }, 0);
    const noteDiscount = parseDecimal(discountText);
    return Math.max(0, Math.round((itemsNet - noteDiscount) * 100) / 100);
  }, [items, discountText]);

  const updateItem = (idx: number, patch: Partial<PurchaseItem>) => {
    setItems((prev) => prev.map((it, i) => (i === idx ? { ...it, ...patch } : it)));
  };

  const removeItem = (idx: number) => {
    setItems((prev) => prev.filter((_, i) => i !== idx));
  };

  const handleConfirm = async () => {
    if (!draft) return;
    if (!selectedUserId) {
      Alert.alert('Comprador obrigatório', 'Selecione qual morador realizou esta compra.');
      return;
    }
    if (items.length === 0) {
      Alert.alert('Sem itens', 'A compra precisa conter pelo menos um item para ser confirmada.');
      return;
    }

    const sanitizedItems = items.map((it) => ({
      ...it,
      raw_description: it.raw_description.trim() || 'Item sem descrição',
      quantity: it.quantity > 0 ? it.quantity : 1,
      package_size: it.package_size > 0 ? it.package_size : 1,
      package_unit: it.package_unit || 'un',
      total_price: Math.max(0, Number(it.total_price) || 0),
      discount: Math.max(0, Number(it.discount) || 0),
    }));

    setSubmitting(true);
    try {
      const confirmed = await api.confirmPurchase(draft.id, {
        user_id: selectedUserId,
        store_id: selectedStoreId || draft.store_id,
        purchased_at: draft.purchased_at,
        origin: draft.origin,
        fiscal_key: draft.fiscal_key,
        discount: parseDecimal(discountText),
        is_shared: isShared,
        items: sanitizedItems,
      });

      Alert.alert(
        'Compra Confirmada!',
        `Compra de ${formatBRL(confirmed.total_amount)} confirmada e contabilizada no Pechincha.`,
        [{ text: 'OK', onPress: () => router.back() }]
      );
    } catch (err: unknown) {
      Alert.alert(
        'Erro ao Confirmar',
        err instanceof Error ? err.message : 'Não foi possível confirmar a compra.'
      );
    } finally {
      setSubmitting(false);
    }
  };

  if (loading) {
    return (
      <View className="flex-1 bg-dark-900 items-center justify-center p-6">
        <ActivityIndicator size="large" color="#10b981" />
        <Text className="text-slate-400 text-xs mt-3">Carregando itens extraídos…</Text>
      </View>
    );
  }

  if (loadError || !draft) {
    return (
      <View className="flex-1 bg-dark-900 items-center justify-center p-6">
        <AlertCircle size={36} color="#f43f5e" />
        <Text className="text-white font-bold text-base mt-3 text-center">
          Não foi possível abrir o rascunho
        </Text>
        <Text className="text-slate-400 text-xs text-center mt-1 mb-5">
          {loadError || 'Compra não encontrada.'}
        </Text>
        <TouchableOpacity
          onPress={() => router.back()}
          className="bg-dark-800 border border-dark-700 px-5 py-2.5 rounded-xl"
        >
          <Text className="text-white text-xs font-semibold">Voltar</Text>
        </TouchableOpacity>
      </View>
    );
  }

  if (draft.status !== 'DRAFT') {
    return (
      <View className="flex-1 bg-dark-900 items-center justify-center p-6">
        <CheckCircle2 size={36} color="#10b981" />
        <Text className="text-white font-bold text-base mt-3">Compra já confirmada</Text>
        <Text className="text-slate-400 text-xs text-center mt-1 mb-5">
          Esta nota de {formatBRL(draft.total_amount)} já foi confirmada e contabilizada.
        </Text>
        <TouchableOpacity
          onPress={() => router.back()}
          className="bg-emerald-500 px-5 py-2.5 rounded-xl"
        >
          <Text className="text-white text-xs font-bold">Fechar</Text>
        </TouchableOpacity>
      </View>
    );
  }

  return (
    <View className="flex-1 bg-dark-900">
      <ScrollView className="flex-1 px-4 pt-3" keyboardShouldPersistTaps="handled">
        {/* Banner de rascunho */}
        <View className="bg-amber-500/10 border border-amber-500/30 rounded-2xl p-3.5 mb-4">
          <Text className="text-amber-300 font-bold text-xs uppercase tracking-wider">
            Rascunho aguardando confirmação ({draft.origin})
          </Text>
          <Text className="text-slate-300 text-xs mt-1">
            Confira os dados abaixo e confirme para que a compra entre nos gastos do mês, despensa e rateio.
          </Text>
        </View>

        {/* Data da compra */}
        <View className="bg-dark-800 border border-dark-700 rounded-xl px-4 py-3 mb-3 flex-row items-center justify-between">
          <View className="flex-row items-center">
            <Calendar size={15} color="#94a3b8" />
            <Text className="text-slate-400 text-xs ml-2">Data da compra</Text>
          </View>
          <Text className="text-white text-xs font-semibold">
            {formatDateBR(draft.purchased_at)}
          </Text>
        </View>

        {/* Comprador */}
        <View className="bg-dark-800 border border-dark-700 rounded-xl p-3.5 mb-3">
          <View className="flex-row items-center mb-2">
            <UserIcon size={14} color="#10b981" />
            <Text className="text-slate-300 text-xs font-semibold ml-1.5">Quem pagou?</Text>
          </View>
          <ScrollView horizontal showsHorizontalScrollIndicator={false}>
            <View className="flex-row gap-2">
              {users.map((u) => {
                const selected = u.id === selectedUserId;
                return (
                  <TouchableOpacity
                    key={u.id}
                    onPress={() => setSelectedUserId(u.id)}
                    className={`px-3 py-2 rounded-lg border ${
                      selected
                        ? 'bg-emerald-500/20 border-emerald-500'
                        : 'bg-dark-900 border-dark-700'
                    }`}
                  >
                    <Text
                      className={`text-xs font-semibold ${
                        selected ? 'text-emerald-300' : 'text-slate-300'
                      }`}
                    >
                      {u.name}
                    </Text>
                  </TouchableOpacity>
                );
              })}
            </View>
          </ScrollView>
        </View>

        {/* Estabelecimento */}
        <View className="bg-dark-800 border border-dark-700 rounded-xl p-3.5 mb-3">
          <View className="flex-row items-center mb-2">
            <StoreIcon size={14} color="#10b981" />
            <Text className="text-slate-300 text-xs font-semibold ml-1.5">Estabelecimento</Text>
          </View>
          <ScrollView horizontal showsHorizontalScrollIndicator={false}>
            <View className="flex-row gap-2">
              {stores.map((s) => {
                const selected = s.id === selectedStoreId;
                return (
                  <TouchableOpacity
                    key={s.id}
                    onPress={() => setSelectedStoreId(s.id)}
                    className={`px-3 py-2 rounded-lg border ${
                      selected
                        ? 'bg-emerald-500/20 border-emerald-500'
                        : 'bg-dark-900 border-dark-700'
                    }`}
                  >
                    <Text
                      className={`text-xs font-semibold ${
                        selected ? 'text-emerald-300' : 'text-slate-300'
                      }`}
                    >
                      {s.name}
                    </Text>
                  </TouchableOpacity>
                );
              })}
            </View>
          </ScrollView>
        </View>

        {/* Compra compartilhada + desconto */}
        <View className="bg-dark-800 border border-dark-700 rounded-xl p-3.5 mb-4">
          <View className="flex-row items-center justify-between mb-3">
            <View className="flex-1 mr-3">
              <Text className="text-white text-xs font-semibold">Entra no rateio da casa</Text>
              <Text className="text-slate-400 text-[11px]">
                Desmarque se for uma compra 100% pessoal
              </Text>
            </View>
            <Switch
              value={isShared}
              onValueChange={setIsShared}
              trackColor={{ false: '#334155', true: '#10b981' }}
              thumbColor="#ffffff"
            />
          </View>

          <View className="flex-row items-center justify-between border-t border-dark-700 pt-3">
            <Text className="text-slate-300 text-xs">Desconto extra na nota (R$)</Text>
            <TextInput
              value={discountText}
              onChangeText={setDiscountText}
              keyboardType="decimal-pad"
              className="bg-dark-900 border border-dark-700 text-white rounded-lg px-3 py-1.5 text-xs font-mono w-24 text-right"
            />
          </View>
        </View>

        {/* Itens extraídos */}
        <View className="mb-6">
          <Text className="text-slate-400 text-xs font-semibold uppercase tracking-wider mb-2">
            Itens ({items.length})
          </Text>

          {items.map((item, idx) => (
            <View
              key={item.id || String(idx)}
              className="bg-dark-800 border border-dark-700 rounded-xl p-3 mb-2.5"
            >
              <View className="flex-row items-center justify-between mb-2">
                <TextInput
                  value={item.raw_description}
                  onChangeText={(text) =>
                    updateItem(idx, {
                      raw_description: text,
                      canonical_product_id: undefined,
                      canonical_product_name: undefined,
                      skip_auto_match: false,
                    })
                  }
                  placeholder="Descrição do produto"
                  placeholderTextColor="#64748b"
                  className="flex-1 bg-dark-900 border border-dark-700 text-white rounded-lg px-2.5 py-2 text-xs mr-2"
                />
                {items.length > 1 && (
                  <TouchableOpacity
                    onPress={() => removeItem(idx)}
                    className="p-2"
                    accessibilityLabel="Remover item"
                  >
                    <Trash2 size={15} color="#f43f5e" />
                  </TouchableOpacity>
                )}
              </View>

              {item.canonical_product_id ? (
                <View className="flex-row items-center justify-between mb-2 px-1">
                  <Text className="text-emerald-400 text-[10px] flex-1 mr-2" numberOfLines={1}>
                    ● {item.canonical_product_name ? `Vinculado: ${item.canonical_product_name}` : 'Vinculado ao catálogo'}
                  </Text>
                  <TouchableOpacity
                    onPress={() =>
                      updateItem(idx, {
                        canonical_product_id: undefined,
                        canonical_product_name: undefined,
                        skip_auto_match: true,
                      })
                    }
                  >
                    <Text className="text-slate-400 text-[10px] underline">Desvincular</Text>
                  </TouchableOpacity>
                </View>
              ) : item.skip_auto_match ? (
                <View className="mb-2 px-1">
                  <Text className="text-amber-400 text-[10px]">
                    ● Será cadastrado como novo produto
                  </Text>
                </View>
              ) : null}

              <View className="flex-row gap-2">
                <View className="flex-1">
                  <Text className="text-slate-500 text-[10px] mb-1">Qtd</Text>
                  <TextInput
                    value={String(item.quantity)}
                    onChangeText={(t) => updateItem(idx, { quantity: parseDecimal(t) || 1 })}
                    keyboardType="decimal-pad"
                    className="bg-dark-900 border border-dark-700 text-white rounded-lg px-2.5 py-1.5 text-xs font-mono"
                  />
                </View>

                <View className="flex-1">
                  <Text className="text-slate-500 text-[10px] mb-1">Emb. ({item.package_unit})</Text>
                  <TextInput
                    value={String(item.package_size)}
                    onChangeText={(t) => updateItem(idx, { package_size: parseDecimal(t) || 1 })}
                    keyboardType="decimal-pad"
                    className="bg-dark-900 border border-dark-700 text-white rounded-lg px-2.5 py-1.5 text-xs font-mono"
                  />
                </View>

                <View className="flex-1">
                  <Text className="text-slate-500 text-[10px] mb-1">Total (R$)</Text>
                  <TextInput
                    value={String(item.total_price)}
                    onChangeText={(t) => updateItem(idx, { total_price: parseDecimal(t) })}
                    keyboardType="decimal-pad"
                    className="bg-dark-900 border border-dark-700 text-emerald-400 rounded-lg px-2.5 py-1.5 text-xs font-mono font-bold"
                  />
                </View>
              </View>
            </View>
          ))}
        </View>
      </ScrollView>

      {/* Rodapé fixo com total e botão confirmar */}
      <View className="bg-dark-800 border-t border-dark-700 px-4 py-3.5 flex-row items-center justify-between">
        <View>
          <Text className="text-slate-400 text-[11px]">Total a confirmar</Text>
          <Text className="text-emerald-400 text-lg font-bold font-mono">
            {formatBRL(computedTotal)}
          </Text>
        </View>

        <TouchableOpacity
          onPress={handleConfirm}
          disabled={submitting}
          className="bg-emerald-500 px-5 py-3 rounded-xl flex-row items-center justify-center"
        >
          {submitting ? (
            <ActivityIndicator size="small" color="#ffffff" />
          ) : (
            <>
              <CheckCircle2 size={16} color="#ffffff" />
              <Text className="text-white font-bold text-sm ml-1.5">Confirmar Compra</Text>
            </>
          )}
        </TouchableOpacity>
      </View>
    </View>
  );
}
