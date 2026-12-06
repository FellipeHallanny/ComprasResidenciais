import { useState, useEffect } from 'react';
import {
  View,
  Text,
  ScrollView,
  TextInput,
  TouchableOpacity,
  ActivityIndicator,
  Alert,
} from 'react-native';
import { useLocalSearchParams } from 'expo-router';
import { Store as StoreIcon, Users, Plus, Trash2, Search } from 'lucide-react-native';
import { api } from '../../services/api';
import { useAuth } from '../../contexts/auth';
import type { Store, User } from '../../types';

type SectionTab = 'stores' | 'users';

export default function ManageHouseholdModal() {
  const params = useLocalSearchParams<{ tab?: string }>();
  const { isAdmin } = useAuth();

  const [tab, setTab] = useState<SectionTab>(params.tab === 'users' ? 'users' : 'stores');
  const [stores, setStores] = useState<Store[]>([]);
  const [users, setUsers] = useState<User[]>([]);
  const [loading, setLoading] = useState(true);

  // Form Loja
  const [storeName, setStoreName] = useState('');
  const [storeCnpj, setStoreCnpj] = useState('');
  const [storeCep, setStoreCep] = useState('');
  const [storeAddress, setStoreAddress] = useState('');
  const [lookingUp, setLookingUp] = useState(false);
  const [savingStore, setSavingStore] = useState(false);

  // Form Morador
  const [userName, setUserName] = useState('');
  const [userEmail, setUserEmail] = useState('');
  const [userPhone, setUserPhone] = useState('');
  const [userPassword, setUserPassword] = useState('');
  const [userRole, setUserRole] = useState<'MEMBER' | 'ADMIN'>('MEMBER');
  const [savingUser, setSavingUser] = useState(false);

  const loadAll = async () => {
    setLoading(true);
    try {
      const [s, u] = await Promise.all([api.getStores(), api.getUsers()]);
      setStores(s);
      setUsers(u);
    } catch (err: unknown) {
      Alert.alert('Erro', err instanceof Error ? err.message : 'Falha ao carregar dados.');
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    loadAll();
  }, []);

  const handleLookupCnpj = async () => {
    const clean = storeCnpj.replace(/\D/g, '');
    if (clean.length !== 14) {
      Alert.alert('CNPJ inválido', 'Informe os 14 dígitos do CNPJ.');
      return;
    }
    setLookingUp(true);
    try {
      const details = await api.lookupCNPJ(clean);
      setStoreName(details.nome_fantasia || details.razao_social || storeName);
      setStoreAddress(details.formatted_address || storeAddress);
    } catch (err: unknown) {
      Alert.alert('Consulta CNPJ', err instanceof Error ? err.message : 'CNPJ não encontrado.');
    } finally {
      setLookingUp(false);
    }
  };

  const handleLookupCep = async () => {
    const clean = storeCep.replace(/\D/g, '');
    if (clean.length !== 8) {
      Alert.alert('CEP inválido', 'Informe os 8 dígitos do CEP.');
      return;
    }
    setLookingUp(true);
    try {
      const details = await api.lookupCEP(clean);
      setStoreAddress(details.formatted_address || storeAddress);
    } catch (err: unknown) {
      Alert.alert('Consulta CEP', err instanceof Error ? err.message : 'CEP não encontrado.');
    } finally {
      setLookingUp(false);
    }
  };

  const handleCreateStore = async () => {
    if (!storeName.trim()) {
      Alert.alert('Nome obrigatório', 'Informe o nome do estabelecimento.');
      return;
    }
    setSavingStore(true);
    try {
      await api.createStore(storeName.trim(), storeCnpj.trim(), storeAddress.trim());
      setStoreName('');
      setStoreCnpj('');
      setStoreCep('');
      setStoreAddress('');
      await loadAll();
    } catch (err: unknown) {
      Alert.alert('Erro', err instanceof Error ? err.message : 'Falha ao cadastrar loja.');
    } finally {
      setSavingStore(false);
    }
  };

  const handleDeleteStore = (s: Store) => {
    Alert.alert('Excluir estabelecimento', `Remover "${s.name}"?`, [
      { text: 'Cancelar', style: 'cancel' },
      {
        text: 'Excluir',
        style: 'destructive',
        onPress: async () => {
          try {
            await api.deleteStore(s.id);
            await loadAll();
          } catch (err: unknown) {
            Alert.alert('Erro', err instanceof Error ? err.message : 'Falha ao excluir loja.');
          }
        },
      },
    ]);
  };

  const handleCreateUser = async () => {
    if (!userName.trim()) {
      Alert.alert('Nome obrigatório', 'Informe o nome do morador.');
      return;
    }
    setSavingUser(true);
    try {
      await api.createUser({
        name: userName.trim(),
        email: userEmail.trim(),
        phone: userPhone.trim(),
        password: userPassword,
        role: isAdmin ? userRole : 'MEMBER',
      });
      setUserName('');
      setUserEmail('');
      setUserPhone('');
      setUserPassword('');
      setUserRole('MEMBER');
      await loadAll();
    } catch (err: unknown) {
      Alert.alert('Erro', err instanceof Error ? err.message : 'Falha ao cadastrar morador.');
    } finally {
      setSavingUser(false);
    }
  };

  const handleDeleteUser = (u: User) => {
    if (!isAdmin) return;
    Alert.alert('Remover morador', `Excluir ou bloquear "${u.name}"?`, [
      { text: 'Cancelar', style: 'cancel' },
      {
        text: 'Confirmar',
        style: 'destructive',
        onPress: async () => {
          try {
            const res = await api.deleteUser(u.id);
            Alert.alert('Morador atualizado', res.message);
            await loadAll();
          } catch (err: unknown) {
            Alert.alert('Erro', err instanceof Error ? err.message : 'Falha ao remover morador.');
          }
        },
      },
    ]);
  };

  return (
    <ScrollView className="flex-1 bg-dark-900 px-4 pt-3" keyboardShouldPersistTaps="handled">
      {/* Alternador Lojas / Moradores */}
      <View className="flex-row bg-dark-800 border border-dark-700 rounded-xl p-1 mb-4">
        <TouchableOpacity
          onPress={() => setTab('stores')}
          className={`flex-1 py-2 rounded-lg flex-row items-center justify-center ${
            tab === 'stores' ? 'bg-emerald-500' : ''
          }`}
        >
          <StoreIcon size={14} color={tab === 'stores' ? '#090d16' : '#94a3b8'} />
          <Text className={`text-xs font-bold ml-1.5 ${tab === 'stores' ? 'text-slate-950' : 'text-slate-300'}`}>
            Lojas ({stores.length})
          </Text>
        </TouchableOpacity>

        <TouchableOpacity
          onPress={() => setTab('users')}
          className={`flex-1 py-2 rounded-lg flex-row items-center justify-center ${
            tab === 'users' ? 'bg-emerald-500' : ''
          }`}
        >
          <Users size={14} color={tab === 'users' ? '#090d16' : '#94a3b8'} />
          <Text className={`text-xs font-bold ml-1.5 ${tab === 'users' ? 'text-slate-950' : 'text-slate-300'}`}>
            Moradores ({users.length})
          </Text>
        </TouchableOpacity>
      </View>

      {loading ? (
        <ActivityIndicator size="small" color="#10b981" className="py-12" />
      ) : tab === 'stores' ? (
        <>
          <View className="bg-dark-800 border border-dark-700 rounded-2xl p-4 mb-4">
            <Text className="text-white font-bold text-sm mb-3">Novo Estabelecimento</Text>

            <View className="flex-row items-center gap-2 mb-2.5">
              <TextInput
                value={storeCnpj}
                onChangeText={setStoreCnpj}
                placeholder="CNPJ (opcional, 14 dígitos)"
                placeholderTextColor="#64748b"
                keyboardType="number-pad"
                className="flex-1 bg-dark-900 border border-dark-700 text-white rounded-xl px-3 py-2.5 text-xs font-mono"
              />
              <TouchableOpacity
                onPress={handleLookupCnpj}
                disabled={lookingUp}
                className="bg-dark-900 border border-dark-700 px-3 py-2.5 rounded-xl flex-row items-center"
              >
                <Search size={13} color="#10b981" />
                <Text className="text-emerald-300 text-xs font-semibold ml-1">CNPJ</Text>
              </TouchableOpacity>
            </View>

            <TextInput
              value={storeName}
              onChangeText={setStoreName}
              placeholder="Nome do mercado *"
              placeholderTextColor="#64748b"
              className="bg-dark-900 border border-dark-700 text-white rounded-xl px-3 py-2.5 text-xs mb-2.5"
            />

            <View className="flex-row items-center gap-2 mb-2.5">
              <TextInput
                value={storeCep}
                onChangeText={setStoreCep}
                placeholder="CEP (opcional, 8 dígitos)"
                placeholderTextColor="#64748b"
                keyboardType="number-pad"
                className="flex-1 bg-dark-900 border border-dark-700 text-white rounded-xl px-3 py-2.5 text-xs font-mono"
              />
              <TouchableOpacity
                onPress={handleLookupCep}
                disabled={lookingUp}
                className="bg-dark-900 border border-dark-700 px-3 py-2.5 rounded-xl flex-row items-center"
              >
                <Search size={13} color="#10b981" />
                <Text className="text-emerald-300 text-xs font-semibold ml-1">CEP</Text>
              </TouchableOpacity>
            </View>

            <TextInput
              value={storeAddress}
              onChangeText={setStoreAddress}
              placeholder="Endereço (opcional)"
              placeholderTextColor="#64748b"
              className="bg-dark-900 border border-dark-700 text-white rounded-xl px-3 py-2.5 text-xs mb-3"
            />

            <TouchableOpacity
              onPress={handleCreateStore}
              disabled={savingStore}
              className="bg-emerald-500 py-2.5 rounded-xl flex-row items-center justify-center"
            >
              {savingStore ? (
                <ActivityIndicator size="small" color="#090d16" />
              ) : (
                <>
                  <Plus size={15} color="#090d16" />
                  <Text className="text-slate-950 font-bold text-xs ml-1">Cadastrar Loja</Text>
                </>
              )}
            </TouchableOpacity>
          </View>

          {stores.map((s) => (
            <View
              key={s.id}
              className="bg-dark-800 border border-dark-700 rounded-xl p-3.5 mb-2 flex-row items-center justify-between"
            >
              <View className="flex-1 mr-2">
                <Text className="text-white font-semibold text-sm">{s.name}</Text>
                {s.cnpj ? <Text className="text-slate-400 text-[11px] font-mono">{s.cnpj}</Text> : null}
                {s.address ? (
                  <Text className="text-slate-500 text-[11px] mt-0.5" numberOfLines={2}>
                    {s.address}
                  </Text>
                ) : null}
              </View>
              {isAdmin && (
                <TouchableOpacity onPress={() => handleDeleteStore(s)} className="p-2">
                  <Trash2 size={15} color="#f43f5e" />
                </TouchableOpacity>
              )}
            </View>
          ))}
        </>
      ) : (
        <>
          {isAdmin && (
          <View className="bg-dark-800 border border-dark-700 rounded-2xl p-4 mb-4">
            <Text className="text-white font-bold text-sm mb-3">Novo Morador</Text>

            <TextInput
              value={userName}
              onChangeText={setUserName}
              placeholder="Nome completo *"
              placeholderTextColor="#64748b"
              className="bg-dark-900 border border-dark-700 text-white rounded-xl px-3 py-2.5 text-xs mb-2.5"
            />
            <TextInput
              value={userEmail}
              onChangeText={setUserEmail}
              placeholder="E-mail de acesso"
              placeholderTextColor="#64748b"
              autoCapitalize="none"
              keyboardType="email-address"
              className="bg-dark-900 border border-dark-700 text-white rounded-xl px-3 py-2.5 text-xs mb-2.5"
            />
            <TextInput
              value={userPhone}
              onChangeText={setUserPhone}
              placeholder="WhatsApp / Telefone"
              placeholderTextColor="#64748b"
              keyboardType="phone-pad"
              className="bg-dark-900 border border-dark-700 text-white rounded-xl px-3 py-2.5 text-xs mb-2.5"
            />
            <TextInput
              value={userPassword}
              onChangeText={setUserPassword}
              placeholder="Senha inicial (opcional)"
              placeholderTextColor="#64748b"
              secureTextEntry
              className="bg-dark-900 border border-dark-700 text-white rounded-xl px-3 py-2.5 text-xs mb-3"
            />

            {isAdmin && (
              <View className="flex-row gap-2 mb-3">
                {(['MEMBER', 'ADMIN'] as const).map((r) => (
                  <TouchableOpacity
                    key={r}
                    onPress={() => setUserRole(r)}
                    className={`flex-1 py-2 rounded-lg border items-center ${
                      userRole === r
                        ? 'bg-emerald-500/20 border-emerald-500'
                        : 'bg-dark-900 border-dark-700'
                    }`}
                  >
                    <Text className={`text-xs font-bold ${userRole === r ? 'text-emerald-300' : 'text-slate-400'}`}>
                      {r === 'ADMIN' ? 'Administrador' : 'Morador'}
                    </Text>
                  </TouchableOpacity>
                ))}
              </View>
            )}

            <TouchableOpacity
              onPress={handleCreateUser}
              disabled={savingUser}
              className="bg-emerald-500 py-2.5 rounded-xl flex-row items-center justify-center"
            >
              {savingUser ? (
                <ActivityIndicator size="small" color="#090d16" />
              ) : (
                <>
                  <Plus size={15} color="#090d16" />
                  <Text className="text-slate-950 font-bold text-xs ml-1">Cadastrar Morador</Text>
                </>
              )}
            </TouchableOpacity>
          </View>
          )}

          {users.map((u) => (
            <View
              key={u.id}
              className="bg-dark-800 border border-dark-700 rounded-xl p-3.5 mb-2 flex-row items-center justify-between"
            >
              <View className="flex-1 mr-2">
                <View className="flex-row items-center gap-2">
                  <Text className="text-white font-semibold text-sm">{u.name}</Text>
                  <View
                    className={`px-1.5 py-0.5 rounded ${
                      u.role === 'ADMIN' ? 'bg-amber-500/20' : 'bg-dark-700'
                    }`}
                  >
                    <Text
                      className={`text-[9px] font-bold uppercase ${
                        u.role === 'ADMIN' ? 'text-amber-300' : 'text-slate-300'
                      }`}
                    >
                      {u.role}
                    </Text>
                  </View>
                </View>
                <Text className="text-slate-400 text-[11px] mt-0.5">
                  {u.email || 'Sem e-mail'} {u.is_blocked ? '• Bloqueado' : ''}
                </Text>
              </View>

              {isAdmin && (
                <TouchableOpacity onPress={() => handleDeleteUser(u)} className="p-2">
                  <Trash2 size={15} color="#f43f5e" />
                </TouchableOpacity>
              )}
            </View>
          ))}
        </>
      )}

      <View className="h-8" />
    </ScrollView>
  );
}
