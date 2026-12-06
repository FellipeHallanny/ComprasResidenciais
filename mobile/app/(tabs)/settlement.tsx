import { useState, useCallback } from 'react';
import {
  View,
  Text,
  ScrollView,
  TouchableOpacity,
  RefreshControl,
  ActivityIndicator,
  Alert,
  Modal,
  TextInput,
} from 'react-native';
import { useFocusEffect, useRouter } from 'expo-router';
import * as Clipboard from 'expo-clipboard';
import { SvgXml } from 'react-native-svg';
import {
  Wallet,
  ArrowRight,
  Copy,
  Check,
  QrCode,
  Settings,
  CheckCircle2,
  History,
  Users,
  X,
} from 'lucide-react-native';
import { api } from '../../services/api';
import { formatBRL, formatDateBR } from '../../services/format';
import { generateQRCodeSVG } from '../../services/qrcode';
import { useAuth } from '../../contexts/auth';
import type {
  HouseholdBalanceView,
  SuggestedTransfer,
  UserBalanceDetail,
} from '../../types';

const PIX_TYPES = ['CPF', 'EMAIL', 'PHONE', 'EVP'] as const;
const PAYMENT_METHODS = ['PIX', 'DINHEIRO', 'TRANSFERENCIA', 'OUTRO'] as const;

export default function SettlementScreen() {
  const router = useRouter();
  const { user: currentUser, isAdmin } = useAuth();

  const [balanceData, setBalanceData] = useState<HouseholdBalanceView | null>(null);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [copiedPayload, setCopiedPayload] = useState<string | null>(null);

  // Modal QR Code Pix
  const [qrTransfer, setQrTransfer] = useState<SuggestedTransfer | null>(null);

  // Modal Registrar Pagamento
  const [paymentModalOpen, setPaymentModalOpen] = useState(false);
  const [payFromId, setPayFromId] = useState('');
  const [payToId, setPayToId] = useState('');
  const [payAmountText, setPayAmountText] = useState('');
  const [payMethod, setPayMethod] = useState<string>('PIX');
  const [payNotes, setPayNotes] = useState('Acerto de despesas residenciais');
  const [submittingPayment, setSubmittingPayment] = useState(false);

  // Modal Configurar Pix & Peso
  const [configUser, setConfigUser] = useState<UserBalanceDetail | null>(null);
  const [cfgPixKey, setCfgPixKey] = useState('');
  const [cfgPixType, setCfgPixType] = useState<'CPF' | 'EMAIL' | 'PHONE' | 'EVP'>('CPF');
  const [cfgPixCity, setCfgPixCity] = useState('SAO PAULO');
  const [cfgWeightText, setCfgWeightText] = useState('1.0');
  const [submittingConfig, setSubmittingConfig] = useState(false);

  const loadData = useCallback(async (isPull = false) => {
    if (!isPull) setLoading(true);
    try {
      const data = await api.getHouseholdBalance();
      setBalanceData(data);
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : 'Falha ao carregar rateio.';
      console.log('[Settlement Load Error]', msg);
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

  const handleCopyPix = async (payload: string) => {
    if (!payload) return;
    try {
      await Clipboard.setStringAsync(payload);
      setCopiedPayload(payload);
      setTimeout(() => {
        setCopiedPayload((current) => (current === payload ? null : current));
      }, 3000);
    } catch {
      Alert.alert('Erro ao copiar', 'Não foi possível copiar o código Pix.');
    }
  };

  const openPaymentModal = (st: SuggestedTransfer) => {
    setPayFromId(st.from_user_id);
    setPayToId(st.to_user_id);
    setPayAmountText(st.amount.toFixed(2));
    setPayMethod('PIX');
    setPayNotes('Acerto de despesas residenciais');
    setPaymentModalOpen(true);
  };

  const handleSubmitPayment = async () => {
    const amount = parseFloat(payAmountText.replace(',', '.'));
    if (!payFromId || !payToId || !Number.isFinite(amount) || amount <= 0) {
      Alert.alert('Atenção', 'Informe pagador, recebedor e um valor maior que zero.');
      return;
    }

    setSubmittingPayment(true);
    try {
      await api.createSettlementTransfer({
        from_user_id: payFromId,
        to_user_id: payToId,
        amount,
        payment_method: payMethod,
        notes: payNotes.trim(),
      });
      setPaymentModalOpen(false);
      await loadData(true);
      Alert.alert('Pagamento Registrado', 'O balanço da casa foi atualizado.');
    } catch (err: unknown) {
      Alert.alert('Erro', err instanceof Error ? err.message : 'Falha ao registrar pagamento.');
    } finally {
      setSubmittingPayment(false);
    }
  };

  const openConfigModal = (u: UserBalanceDetail) => {
    setConfigUser(u);
    setCfgPixKey(u.pix_key || '');
    setCfgPixType((u.pix_key_type as 'CPF' | 'EMAIL' | 'PHONE' | 'EVP') || 'CPF');
    setCfgPixCity(u.pix_city || 'SAO PAULO');
    setCfgWeightText(String(u.split_weight || 1.0));
  };

  const handleSubmitConfig = async () => {
    if (!configUser) return;
    const weight = parseFloat(cfgWeightText.replace(',', '.'));
    if (!Number.isFinite(weight) || weight <= 0) {
      Alert.alert('Atenção', 'O peso de rateio deve ser maior que zero.');
      return;
    }

    setSubmittingConfig(true);
    try {
      await api.updateUserSplitConfig(configUser.user_id, {
        pix_key: cfgPixKey.trim(),
        pix_key_type: cfgPixType,
        pix_city: cfgPixCity.trim() || 'SAO PAULO',
        split_weight: weight,
      });
      setConfigUser(null);
      await loadData(true);
      Alert.alert('Configurações salvas', 'Preferências de Pix e rateio atualizadas.');
    } catch (err: unknown) {
      Alert.alert('Erro', err instanceof Error ? err.message : 'Falha ao atualizar configurações.');
    } finally {
      setSubmittingConfig(false);
    }
  };

  const recentTransfers = balanceData?.recent_transfers || [];

  return (
    <View className="flex-1 bg-dark-900">
      <ScrollView
        className="flex-1 px-4 pt-3"
        refreshControl={
          <RefreshControl
            refreshing={refreshing}
            onRefresh={() => {
              setRefreshing(true);
              loadData(true);
            }}
            tintColor="#10b981"
          />
        }
      >
        <View className="flex-row items-center justify-between mb-3">
          <View className="flex-1 mr-2">
            <Text className="text-xl font-bold text-white">Rateio Doméstico (Pix)</Text>
            <Text className="text-slate-400 text-xs">
              Divisão proporcional aos pesos de consumo de cada morador
            </Text>
          </View>
          <TouchableOpacity
            onPress={() => router.push({ pathname: '/modal/manage-household', params: { tab: 'users' } })}
            className="bg-dark-800 border border-dark-700 px-3 py-2 rounded-xl flex-row items-center"
          >
            <Users size={14} color="#10b981" />
            <Text className="text-slate-200 text-xs font-semibold ml-1.5">Moradores</Text>
          </TouchableOpacity>
        </View>

        {loading ? (
          <ActivityIndicator size="small" color="#10b981" className="py-12" />
        ) : (
          <>
            {/* Resumo */}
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

            {/* Saldos Individuais */}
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
                  const isCreditor = u.current_balance > 0.009;
                  const isDebtor = u.current_balance < -0.009;
                  const canEditConfig = isAdmin || currentUser?.id === u.user_id;

                  return (
                    <View
                      key={u.user_id}
                      className="bg-dark-800 border border-dark-700 rounded-xl p-3.5 mb-2.5"
                    >
                      <View className="flex-row items-center justify-between">
                        <View className="flex-1 mr-2">
                          <View className="flex-row items-center gap-2">
                            <Text className="text-white font-semibold text-sm">{u.user_name}</Text>
                            <Text className="text-slate-500 text-[10px]">
                              Peso {u.split_weight.toFixed(1)} ({u.share_percentage.toFixed(0)}%)
                            </Text>
                          </View>
                          <Text className="text-slate-400 text-xs mt-0.5">
                            Pago: {formatBRL(u.total_paid)} • Cota: {formatBRL(u.fair_share)}
                          </Text>
                          {Math.abs(u.net_transfers) > 0.009 && (
                            <Text className="text-slate-500 text-[11px] mt-0.5">
                              Pix realizados/recebidos: {u.net_transfers > 0 ? '+' : ''}
                              {formatBRL(u.net_transfers)}
                            </Text>
                          )}
                        </View>

                        <View className="items-end">
                          <Text
                            className={`font-bold text-sm font-mono ${
                              isCreditor ? 'text-emerald-400' : isDebtor ? 'text-rose-400' : 'text-slate-400'
                            }`}
                          >
                            {isCreditor ? '+' : ''}
                            {formatBRL(isCreditor || isDebtor ? u.current_balance : 0)}
                          </Text>
                          <Text className="text-slate-500 text-[10px] uppercase font-semibold mt-0.5">
                            {isCreditor ? 'A Receber' : isDebtor ? 'A Pagar' : 'Quitado'}
                          </Text>
                        </View>
                      </View>

                      <View className="flex-row items-center justify-between border-t border-dark-700/60 pt-2 mt-2.5">
                        {u.pix_key ? (
                          <Text className="text-emerald-400 text-[11px] font-medium">
                            Pix ({u.pix_key_type || 'OK'}) cadastrado
                          </Text>
                        ) : (
                          <Text className="text-amber-400 text-[11px]">Chave Pix não cadastrada</Text>
                        )}

                        {canEditConfig && (
                          <TouchableOpacity
                            onPress={() => openConfigModal(u)}
                            className="flex-row items-center bg-dark-900 border border-dark-700 px-2.5 py-1 rounded-lg"
                          >
                            <Settings size={11} color="#94a3b8" />
                            <Text className="text-slate-300 text-[11px] font-semibold ml-1">
                              Pix / Peso
                            </Text>
                          </TouchableOpacity>
                        )}
                      </View>
                    </View>
                  );
                })
              )}
            </View>

            {/* Transferências Sugeridas */}
            <View className="mb-5">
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
                balanceData.suggested_transfers.map((st, idx) => {
                  const isCopied = copiedPayload === st.pix_payload;
                  const canRegister =
                    isAdmin ||
                    currentUser?.id === st.from_user_id ||
                    currentUser?.id === st.to_user_id;

                  return (
                    <View
                      key={idx}
                      className="bg-dark-800 border border-emerald-500/20 rounded-xl p-4 mb-3"
                    >
                      <View className="flex-row items-center justify-between mb-2">
                        <Text className="text-slate-200 font-semibold text-sm">{st.from_user_name}</Text>
                        <ArrowRight size={15} color="#10b981" />
                        <Text className="text-slate-200 font-semibold text-sm">{st.to_user_name}</Text>
                      </View>

                      <Text className="text-2xl font-bold text-emerald-400 font-mono mb-3">
                        {formatBRL(st.amount)}
                      </Text>

                      <View className="flex-row flex-wrap gap-2 border-t border-dark-700/80 pt-3">
                        {st.pix_payload ? (
                          <>
                            <TouchableOpacity
                              onPress={() => handleCopyPix(st.pix_payload)}
                              className="bg-emerald-500/20 border border-emerald-500/30 px-3 py-2 rounded-lg flex-row items-center"
                            >
                              {isCopied ? (
                                <>
                                  <Check size={13} color="#10b981" />
                                  <Text className="text-emerald-300 text-xs font-semibold ml-1.5">Copiado!</Text>
                                </>
                              ) : (
                                <>
                                  <Copy size={13} color="#10b981" />
                                  <Text className="text-emerald-300 text-xs font-semibold ml-1.5">Copiar Pix</Text>
                                </>
                              )}
                            </TouchableOpacity>

                            <TouchableOpacity
                              onPress={() => setQrTransfer(st)}
                              className="bg-dark-900 border border-dark-700 px-3 py-2 rounded-lg flex-row items-center"
                            >
                              <QrCode size={13} color="#e2e8f0" />
                              <Text className="text-slate-200 text-xs font-semibold ml-1.5">QR Code</Text>
                            </TouchableOpacity>
                          </>
                        ) : (
                          <Text className="text-amber-400/90 text-xs self-center">
                            {st.to_user_name} ainda não cadastrou chave Pix
                          </Text>
                        )}

                        {canRegister && (
                          <TouchableOpacity
                            onPress={() => openPaymentModal(st)}
                            className="bg-emerald-500 px-3 py-2 rounded-lg flex-row items-center"
                          >
                            <CheckCircle2 size={13} color="#ffffff" />
                            <Text className="text-white text-xs font-bold ml-1.5">Registrar Pagamento</Text>
                          </TouchableOpacity>
                        )}
                      </View>
                    </View>
                  );
                })
              )}
            </View>

            {/* Histórico de Transferências Recentes */}
            {recentTransfers.length > 0 && (
              <View className="mb-8">
                <View className="flex-row items-center mb-2">
                  <History size={14} color="#10b981" />
                  <Text className="text-xs font-semibold text-slate-400 uppercase tracking-wider ml-1.5">
                    Histórico de Quitações ({recentTransfers.length})
                  </Text>
                </View>

                {recentTransfers.map((rt) => (
                  <View
                    key={rt.id}
                    className="bg-dark-800 border border-dark-700 rounded-xl p-3 mb-2 flex-row items-center justify-between"
                  >
                    <View className="flex-1 mr-2">
                      <Text className="text-white text-xs font-semibold">
                        {rt.from_user_name} → {rt.to_user_name}
                      </Text>
                      <Text className="text-slate-400 text-[11px] mt-0.5">
                        {formatDateBR(rt.transferred_at)} • {rt.payment_method}
                        {rt.notes ? ` • ${rt.notes}` : ''}
                      </Text>
                    </View>
                    <Text className="text-emerald-400 text-xs font-bold font-mono">
                      {formatBRL(rt.amount)}
                    </Text>
                  </View>
                ))}
              </View>
            )}
          </>
        )}
      </ScrollView>

      {/* Modal QR Code Pix */}
      <Modal visible={Boolean(qrTransfer)} transparent animationType="fade" onRequestClose={() => setQrTransfer(null)}>
        <View className="flex-1 bg-black/75 items-center justify-center px-6">
          {qrTransfer && (
            <View className="w-full max-w-sm bg-dark-800 border border-dark-700 rounded-2xl p-5 items-center">
              <View className="flex-row items-center justify-between w-full mb-3">
                <Text className="text-white font-bold text-base">QR Code Pix</Text>
                <TouchableOpacity onPress={() => setQrTransfer(null)} className="p-1">
                  <X size={18} color="#94a3b8" />
                </TouchableOpacity>
              </View>

              <Text className="text-slate-300 text-xs text-center mb-1">
                {qrTransfer.from_user_name} → {qrTransfer.to_user_name}
              </Text>
              <Text className="text-emerald-400 text-2xl font-bold font-mono mb-4">
                {formatBRL(qrTransfer.amount)}
              </Text>

              <View className="bg-white p-3 rounded-2xl mb-4">
                <SvgXml xml={generateQRCodeSVG(qrTransfer.pix_payload)} width={210} height={210} />
              </View>

              <TouchableOpacity
                onPress={() => handleCopyPix(qrTransfer.pix_payload)}
                className="w-full bg-emerald-500 py-3 rounded-xl flex-row items-center justify-center"
              >
                <Copy size={15} color="#ffffff" />
                <Text className="text-white font-bold text-xs ml-2">
                  {copiedPayload === qrTransfer.pix_payload ? 'Código Pix Copiado!' : 'Copiar Pix Copia e Cola'}
                </Text>
              </TouchableOpacity>
            </View>
          )}
        </View>
      </Modal>

      {/* Modal Registrar Pagamento */}
      <Modal
        visible={paymentModalOpen}
        transparent
        animationType="fade"
        onRequestClose={() => setPaymentModalOpen(false)}
      >
        <View className="flex-1 bg-black/75 items-center justify-center px-5">
          <View className="w-full max-w-md bg-dark-800 border border-dark-700 rounded-2xl p-5">
            <View className="flex-row items-center justify-between mb-3">
              <Text className="text-white font-bold text-base">Registrar Pagamento</Text>
              <TouchableOpacity onPress={() => setPaymentModalOpen(false)} className="p-1">
                <X size={18} color="#94a3b8" />
              </TouchableOpacity>
            </View>

            <Text className="text-slate-400 text-xs mb-1">Valor transferido (R$)</Text>
            <TextInput
              value={payAmountText}
              onChangeText={setPayAmountText}
              keyboardType="decimal-pad"
              className="bg-dark-900 border border-dark-700 text-white rounded-xl px-3.5 py-2.5 text-base font-mono font-bold mb-3"
            />

            <Text className="text-slate-400 text-xs mb-1.5">Forma de pagamento</Text>
            <View className="flex-row gap-1.5 mb-3">
              {PAYMENT_METHODS.map((m) => (
                <TouchableOpacity
                  key={m}
                  onPress={() => setPayMethod(m)}
                  className={`flex-1 py-2 rounded-lg border items-center ${
                    payMethod === m ? 'bg-emerald-500/20 border-emerald-500' : 'bg-dark-900 border-dark-700'
                  }`}
                >
                  <Text className={`text-[10px] font-bold ${payMethod === m ? 'text-emerald-300' : 'text-slate-400'}`}>
                    {m}
                  </Text>
                </TouchableOpacity>
              ))}
            </View>

            <Text className="text-slate-400 text-xs mb-1">Observação</Text>
            <TextInput
              value={payNotes}
              onChangeText={setPayNotes}
              placeholder="Ex: Pago pelo app do banco"
              placeholderTextColor="#64748b"
              className="bg-dark-900 border border-dark-700 text-white rounded-xl px-3.5 py-2.5 text-xs mb-4"
            />

            <View className="flex-row justify-end gap-2">
              <TouchableOpacity onPress={() => setPaymentModalOpen(false)} className="px-4 py-2.5">
                <Text className="text-slate-400 text-xs font-semibold">Cancelar</Text>
              </TouchableOpacity>
              <TouchableOpacity
                onPress={handleSubmitPayment}
                disabled={submittingPayment}
                className="bg-emerald-500 px-5 py-2.5 rounded-xl"
              >
                {submittingPayment ? (
                  <ActivityIndicator size="small" color="#ffffff" />
                ) : (
                  <Text className="text-white text-xs font-bold">Confirmar Pagamento</Text>
                )}
              </TouchableOpacity>
            </View>
          </View>
        </View>
      </Modal>

      {/* Modal Configurar Pix & Peso */}
      <Modal visible={Boolean(configUser)} transparent animationType="fade" onRequestClose={() => setConfigUser(null)}>
        <View className="flex-1 bg-black/75 items-center justify-center px-5">
          {configUser && (
            <View className="w-full max-w-md bg-dark-800 border border-dark-700 rounded-2xl p-5">
              <View className="flex-row items-center justify-between mb-3">
                <Text className="text-white font-bold text-base">
                  Pix & Peso: {configUser.user_name}
                </Text>
                <TouchableOpacity onPress={() => setConfigUser(null)} className="p-1">
                  <X size={18} color="#94a3b8" />
                </TouchableOpacity>
              </View>

              <Text className="text-slate-400 text-xs mb-1.5">Tipo da Chave Pix</Text>
              <View className="flex-row gap-1.5 mb-3">
                {PIX_TYPES.map((t) => (
                  <TouchableOpacity
                    key={t}
                    onPress={() => setCfgPixType(t)}
                    className={`flex-1 py-2 rounded-lg border items-center ${
                      cfgPixType === t ? 'bg-emerald-500/20 border-emerald-500' : 'bg-dark-900 border-dark-700'
                    }`}
                  >
                    <Text className={`text-[11px] font-bold ${cfgPixType === t ? 'text-emerald-300' : 'text-slate-400'}`}>
                      {t}
                    </Text>
                  </TouchableOpacity>
                ))}
              </View>

              <Text className="text-slate-400 text-xs mb-1">Chave Pix</Text>
              <TextInput
                value={cfgPixKey}
                onChangeText={setCfgPixKey}
                placeholder="CPF, e-mail, celular ou chave aleatória"
                placeholderTextColor="#64748b"
                autoCapitalize="none"
                className="bg-dark-900 border border-dark-700 text-white rounded-xl px-3.5 py-2.5 text-xs font-mono mb-3"
              />

              <View className="flex-row gap-2 mb-4">
                <View className="flex-1">
                  <Text className="text-slate-400 text-xs mb-1">Cidade</Text>
                  <TextInput
                    value={cfgPixCity}
                    onChangeText={setCfgPixCity}
                    maxLength={15}
                    className="bg-dark-900 border border-dark-700 text-white rounded-xl px-3 py-2.5 text-xs"
                  />
                </View>
                <View className="w-28">
                  <Text className="text-slate-400 text-xs mb-1">Peso de Rateio</Text>
                  <TextInput
                    value={cfgWeightText}
                    onChangeText={setCfgWeightText}
                    keyboardType="decimal-pad"
                    className="bg-dark-900 border border-dark-700 text-white rounded-xl px-3 py-2.5 text-xs font-mono font-bold"
                  />
                </View>
              </View>

              <View className="flex-row justify-end gap-2">
                <TouchableOpacity onPress={() => setConfigUser(null)} className="px-4 py-2.5">
                  <Text className="text-slate-400 text-xs font-semibold">Cancelar</Text>
                </TouchableOpacity>
                <TouchableOpacity
                  onPress={handleSubmitConfig}
                  disabled={submittingConfig}
                  className="bg-emerald-500 px-5 py-2.5 rounded-xl"
                >
                  {submittingConfig ? (
                    <ActivityIndicator size="small" color="#ffffff" />
                  ) : (
                    <Text className="text-white text-xs font-bold">Salvar</Text>
                  )}
                </TouchableOpacity>
              </View>
            </View>
          )}
        </View>
      </Modal>
    </View>
  );
}
