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
import { useRouter } from 'expo-router';
import { Plus, Trash2, CheckCircle2, Store as StoreIcon, User as UserIcon } from 'lucide-react-native';
import { api } from '../../services/api';
import { formatBRL, getTodayDateInput, dateInputToIso } from '../../services/format';
import { useAuth } from '../../contexts/auth';
import type { PurchaseItem, Store, User } from '../../types';

const UNITS = ['kg', 'g', 'L', 'ml', 'un'] as const;

function parseDecimal(text: string): number {
  const n = parseFloat(text.replace(',', '.'));
  return Number.isFinite(n) && n >= 0 ? n : 0;
}

export default function NewPurchaseModal() {
  const router = useRouter();
  const { user: currentUser } = useAuth();

  const [users, setUsers] = useState<User[]>([]);
  const [stores, setStores] = useState<Store[]>([]);
  const [loading, setLoading] = useState(true);

  const [selectedUserId, setSelectedUserId] = useState('');
  const [selectedStoreId, setSelectedStoreId] = useState('');
  const [customStoreName, setCustomStoreName] = useState('');
  const [dateInput, setDateInput] = useState(getTodayDateInput());
  const [isShared, setIsShared] = useState(true);
  const [discountText, setDiscountText] = useState('0');
  const [items, setItems] = useState<PurchaseItem[]>([
    { raw_description: '', quantity: 1, package_size: 1, package_unit: 'kg', total_price: 0 },
  ]);
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    async function load() {
      try {
        const [uRes, sRes] = await Promise.all([api.getUsers(), api.getStores()]);
        setUsers(uRes);
        setStores(sRes);
        setSelectedUserId(currentUser?.id || uRes[0]?.id || '');
        if (sRes.length > 0) setSelectedStoreId(sRes[0].id);
      } catch (err: unknown) {
        Alert.alert('Erro', err instanceof Error ? err.message : 'Falha ao carregar moradores/lojas.');
      } finally {
        setLoading(false);
      }
    }
    load();
  }, [currentUser?.id]);

  const totalAmount = useMemo(() => {
    const sum = items.reduce((acc, it) => acc + Math.max(0, Number(it.total_price) || 0), 0);
    return Math.max(0, Math.round((sum - parseDecimal(discountText)) * 100) / 100);
  }, [items, discountText]);

  const updateItem = (idx: number, patch: Partial<PurchaseItem>) => {
    setItems((prev) => prev.map((it, i) => (i === idx ? { ...it, ...patch } : it)));
  };

  const addItemRow = () => {
    setItems((prev) => [
      ...prev,
      { raw_description: '', quantity: 1, package_size: 1, package_unit: 'un', total_price: 0 },
    ]);
  };

  const removeItemRow = (idx: number) => {
    setItems((prev) => prev.filter((_, i) => i !== idx));
  };

  const handleSubmit = async () => {
    if (!selectedUserId) {
      Alert.alert('Atenção', 'Selecione o morador que pagou a compra.');
      return;
    }

    const validItems = items.filter((it) => it.raw_description.trim() && it.total_price > 0);
    if (validItems.length === 0) {
      Alert.alert('Atenção', 'Informe pelo menos um item com descrição e preço maior que zero.');
      return;
    }

    setSubmitting(true);
    try {
      let storeId = selectedStoreId;
      if (!storeId && customStoreName.trim()) {
        const createdStore = await api.createStore(customStoreName.trim());
        storeId = createdStore.id;
      }
      if (!storeId) {
        Alert.alert('Atenção', 'Selecione um estabelecimento ou informe o nome de uma nova loja.');
        setSubmitting(false);
        return;
      }

      const created = await api.createManualPurchase({
        user_id: selectedUserId,
        store_id: storeId,
        purchased_at: dateInputToIso(dateInput),
        discount: parseDecimal(discountText),
        is_shared: isShared,
        origin: 'MANUAL',
        items: validItems.map((it) => ({
          ...it,
          raw_description: it.raw_description.trim(),
          quantity: it.quantity > 0 ? it.quantity : 1,
          package_size: it.package_size > 0 ? it.package_size : 1,
        })),
      });

      Alert.alert('Compra Registrada!', `Compra de ${formatBRL(created.total_amount)} salva com sucesso.`, [
        { text: 'OK', onPress: () => router.back() },
      ]);
    } catch (err: unknown) {
      Alert.alert('Erro ao Salvar', err instanceof Error ? err.message : 'Falha ao cadastrar compra.');
    } finally {
      setSubmitting(false);
    }
  };

  if (loading) {
    return (
      <View className="flex-1 bg-dark-900 items-center justify-center">
        <ActivityIndicator size="large" color="#10b981" />
      </View>
    );
  }

  return (
    <View className="flex-1 bg-dark-900">
      <ScrollView className="flex-1 px-4 pt-3" keyboardShouldPersistTaps="handled">
        {/* Comprador */}
        <View className="bg-dark-800 border border-dark-700 rounded-xl p-3.5 mb-3">
          <View className="flex-row items-center mb-2">
            <UserIcon size={14} color="#10b981" />
            <Text className="text-slate-300 text-xs font-semibold ml-1.5">Quem pagou?</Text>
          </View>
          <ScrollView horizontal showsHorizontalScrollIndicator={false}>
            <View className="flex-row gap-2">
              {users.map((u) => (
                <TouchableOpacity
                  key={u.id}
                  onPress={() => setSelectedUserId(u.id)}
                  className={`px-3 py-2 rounded-lg border ${
                    u.id === selectedUserId
                      ? 'bg-emerald-500/20 border-emerald-500'
                      : 'bg-dark-900 border-dark-700'
                  }`}
                >
                  <Text
                    className={`text-xs font-semibold ${
                      u.id === selectedUserId ? 'text-emerald-300' : 'text-slate-300'
                    }`}
                  >
                    {u.name}
                  </Text>
                </TouchableOpacity>
              ))}
            </View>
          </ScrollView>
        </View>

        {/* Loja */}
        <View className="bg-dark-800 border border-dark-700 rounded-xl p-3.5 mb-3">
          <View className="flex-row items-center mb-2">
            <StoreIcon size={14} color="#10b981" />
            <Text className="text-slate-300 text-xs font-semibold ml-1.5">Estabelecimento</Text>
          </View>
          <ScrollView horizontal showsHorizontalScrollIndicator={false} className="mb-2">
            <View className="flex-row gap-2">
              {stores.map((s) => (
                <TouchableOpacity
                  key={s.id}
                  onPress={() => {
                    setSelectedStoreId(s.id);
                    setCustomStoreName('');
                  }}
                  className={`px-3 py-2 rounded-lg border ${
                    s.id === selectedStoreId
                      ? 'bg-emerald-500/20 border-emerald-500'
                      : 'bg-dark-900 border-dark-700'
                  }`}
                >
                  <Text
                    className={`text-xs font-semibold ${
                      s.id === selectedStoreId ? 'text-emerald-300' : 'text-slate-300'
                    }`}
                  >
                    {s.name}
                  </Text>
                </TouchableOpacity>
              ))}
              <TouchableOpacity
                onPress={() => setSelectedStoreId('')}
                className={`px-3 py-2 rounded-lg border ${
                  !selectedStoreId
                    ? 'bg-emerald-500/20 border-emerald-500'
                    : 'bg-dark-900 border-dark-700'
                }`}
              >
                <Text className={`text-xs font-semibold ${!selectedStoreId ? 'text-emerald-300' : 'text-slate-300'}`}>
                  + Nova Loja
                </Text>
              </TouchableOpacity>
            </View>
          </ScrollView>

          {!selectedStoreId && (
            <TextInput
              value={customStoreName}
              onChangeText={setCustomStoreName}
              placeholder="Nome do mercado, feira ou padaria"
              placeholderTextColor="#64748b"
              className="bg-dark-900 border border-dark-700 text-white rounded-lg px-3 py-2 text-xs"
            />
          )}
        </View>

        {/* Data + Rateio + Desconto */}
        <View className="bg-dark-800 border border-dark-700 rounded-xl p-3.5 mb-4 gap-3">
          <View className="flex-row items-center justify-between">
            <Text className="text-slate-300 text-xs">Data (AAAA-MM-DD)</Text>
            <TextInput
              value={dateInput}
              onChangeText={setDateInput}
              className="bg-dark-900 border border-dark-700 text-white rounded-lg px-3 py-1.5 text-xs font-mono w-32 text-right"
            />
          </View>

          <View className="flex-row items-center justify-between border-t border-dark-700 pt-2.5">
            <Text className="text-slate-300 text-xs">Desconto total (R$)</Text>
            <TextInput
              value={discountText}
              onChangeText={setDiscountText}
              keyboardType="decimal-pad"
              className="bg-dark-900 border border-dark-700 text-white rounded-lg px-3 py-1.5 text-xs font-mono w-24 text-right"
            />
          </View>

          <View className="flex-row items-center justify-between border-t border-dark-700 pt-2.5">
            <Text className="text-white text-xs font-semibold">Entra no rateio da casa</Text>
            <Switch
              value={isShared}
              onValueChange={setIsShared}
              trackColor={{ false: '#334155', true: '#10b981' }}
              thumbColor="#ffffff"
            />
          </View>
        </View>

        {/* Itens */}
        <View className="mb-6">
          <View className="flex-row items-center justify-between mb-2">
            <Text className="text-slate-400 text-xs font-semibold uppercase tracking-wider">
              Itens ({items.length})
            </Text>
            <TouchableOpacity
              onPress={addItemRow}
              className="bg-emerald-500/20 border border-emerald-500/30 px-2.5 py-1 rounded-lg flex-row items-center"
            >
              <Plus size={13} color="#10b981" />
              <Text className="text-emerald-300 text-xs font-semibold ml-1">Adicionar Item</Text>
            </TouchableOpacity>
          </View>

          {items.map((item, idx) => (
            <View key={idx} className="bg-dark-800 border border-dark-700 rounded-xl p-3 mb-2.5">
              <View className="flex-row items-center mb-2">
                <TextInput
                  value={item.raw_description}
                  onChangeText={(t) => updateItem(idx, { raw_description: t })}
                  placeholder="Ex: Arroz Tipo 1, Tomate, Leite..."
                  placeholderTextColor="#64748b"
                  className="flex-1 bg-dark-900 border border-dark-700 text-white rounded-lg px-2.5 py-2 text-xs mr-2"
                />
                {items.length > 1 && (
                  <TouchableOpacity onPress={() => removeItemRow(idx)} className="p-2">
                    <Trash2 size={15} color="#f43f5e" />
                  </TouchableOpacity>
                )}
              </View>

              <View className="flex-row gap-2 mb-2">
                <View className="flex-1">
                  <Text className="text-slate-500 text-[10px] mb-1">Qtd</Text>
                  <TextInput
                    value={String(item.quantity)}
                    onChangeText={(t) => updateItem(idx, { quantity: parseDecimal(t) || 1 })}
                    keyboardType="decimal-pad"
                    className="bg-dark-900 border border-dark-700 text-white rounded-lg px-2 py-1.5 text-xs font-mono"
                  />
                </View>
                <View className="flex-1">
                  <Text className="text-slate-500 text-[10px] mb-1">Embalagem</Text>
                  <TextInput
                    value={String(item.package_size)}
                    onChangeText={(t) => updateItem(idx, { package_size: parseDecimal(t) || 1 })}
                    keyboardType="decimal-pad"
                    className="bg-dark-900 border border-dark-700 text-white rounded-lg px-2 py-1.5 text-xs font-mono"
                  />
                </View>
                <View className="flex-1">
                  <Text className="text-slate-500 text-[10px] mb-1">Preço Total (R$)</Text>
                  <TextInput
                    value={item.total_price ? String(item.total_price) : ''}
                    onChangeText={(t) => updateItem(idx, { total_price: parseDecimal(t) })}
                    placeholder="0.00"
                    placeholderTextColor="#64748b"
                    keyboardType="decimal-pad"
                    className="bg-dark-900 border border-dark-700 text-emerald-400 rounded-lg px-2 py-1.5 text-xs font-mono font-bold"
                  />
                </View>
              </View>

              <View className="flex-row gap-1.5">
                {UNITS.map((u) => (
                  <TouchableOpacity
                    key={u}
                    onPress={() => updateItem(idx, { package_unit: u })}
                    className={`flex-1 py-1 rounded border items-center ${
                      item.package_unit === u
                        ? 'bg-emerald-500/20 border-emerald-500'
                        : 'bg-dark-900 border-dark-700'
                    }`}
                  >
                    <Text
                      className={`text-[10px] font-bold ${
                        item.package_unit === u ? 'text-emerald-300' : 'text-slate-400'
                      }`}
                    >
                      {u}
                    </Text>
                  </TouchableOpacity>
                ))}
              </View>
            </View>
          ))}
        </View>
      </ScrollView>

      {/* Rodapé */}
      <View className="bg-dark-800 border-t border-dark-700 px-4 py-3.5 flex-row items-center justify-between">
        <View>
          <Text className="text-slate-400 text-[11px]">Total da compra</Text>
          <Text className="text-emerald-400 text-lg font-bold font-mono">{formatBRL(totalAmount)}</Text>
        </View>

        <TouchableOpacity
          onPress={handleSubmit}
          disabled={submitting}
          className="bg-emerald-500 px-5 py-3 rounded-xl flex-row items-center"
        >
          {submitting ? (
            <ActivityIndicator size="small" color="#ffffff" />
          ) : (
            <>
              <CheckCircle2 size={16} color="#ffffff" />
              <Text className="text-white font-bold text-sm ml-1.5">Salvar Compra</Text>
            </>
          )}
        </TouchableOpacity>
      </View>
    </View>
  );
}
