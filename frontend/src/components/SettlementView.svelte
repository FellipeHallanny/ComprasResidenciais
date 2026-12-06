<script lang="ts">
  import { onMount } from 'svelte';
  import type { HouseholdBalanceView, SuggestedTransfer, UserBalanceDetail, SettlementTransfer } from '../types';
  import { api } from '../lib/api';
  import { auth } from '../lib/auth.svelte';
  import { formatDateBR } from '../lib/date';
  import { generateQRCodeSVG } from '../lib/qrcode';
  import {
    Wallet,
    ArrowRight,
    QrCode,
    Copy,
    Check,
    CheckCircle2,
    AlertCircle,
    RotateCcw,
    Sparkles,
    Settings,
    History,
    CreditCard,
    DollarSign,
    Users,
    Shield,
    X,
    Eye,
    Plus
  } from '@lucide/svelte';

  interface Props {
    onuserupdated?: () => void;
  }

  let { onuserupdated }: Props = $props();

  let loading = $state(true);
  let error = $state('');
  let successMessage = $state('');
  let balanceData = $state<HouseholdBalanceView | null>(null);

  // Modal de Pagamento / Quitação
  let isPaymentModalOpen = $state(false);
  let paymentFromUserId = $state('');
  let paymentToUserId = $state('');
  let paymentAmount = $state<number>(0);
  let paymentMethod = $state('PIX');
  let paymentNotes = $state('');
  let isSubmittingPayment = $state(false);

  // Modal de Configuração de Pix & Peso
  let isConfigModalOpen = $state(false);
  let configUserId = $state('');
  let configUserName = $state('');
  let configPixKey = $state('');
  let configPixKeyType = $state<'CPF' | 'EMAIL' | 'PHONE' | 'EVP'>('CPF');
  let configPixCity = $state('SAO PAULO');
  let configSplitWeight = $state(1.0);
  let isSubmittingConfig = $state(false);

  // Estado de cópia do Pix Copia e Cola
  let copiedPayload = $state<string | null>(null);
  let zoomedQrTransfer = $state<SuggestedTransfer | null>(null);

  const brlFormatter = new Intl.NumberFormat('pt-BR', { style: 'currency', currency: 'BRL' });
  function formatCurrencyBR(value: number): string {
    return brlFormatter.format(value);
  }

  async function loadBalance() {
    loading = true;
    error = '';
    try {
      balanceData = await api.getHouseholdBalance();
    } catch (err: any) {
      error = err.message || 'Falha ao carregar balanço de rateio';
    } finally {
      loading = false;
    }
  }

  onMount(() => {
    loadBalance();
  });

  async function handleCopyPix(payload: string) {
    if (!payload) return;
    try {
      await navigator.clipboard.writeText(payload);
      copiedPayload = payload;
      setTimeout(() => {
        if (copiedPayload === payload) copiedPayload = null;
      }, 3000);
    } catch {
      // Fallback
    }
  }

  function openPaymentModal(transfer: SuggestedTransfer) {
    paymentFromUserId = transfer.from_user_id;
    paymentToUserId = transfer.to_user_id;
    paymentAmount = transfer.amount;
    paymentMethod = 'PIX';
    paymentNotes = 'Acerto de despesas residenciais';
    isPaymentModalOpen = true;
  }

  function closePaymentModal() {
    isPaymentModalOpen = false;
  }

  async function submitPayment(e: Event) {
    e.preventDefault();
    if (!paymentFromUserId || !paymentToUserId || paymentAmount <= 0) {
      error = 'Informe os moradores e um valor válido para o pagamento.';
      return;
    }

    isSubmittingPayment = true;
    error = '';
    try {
      await api.createSettlementTransfer({
        from_user_id: paymentFromUserId,
        to_user_id: paymentToUserId,
        amount: paymentAmount,
        payment_method: paymentMethod,
        notes: paymentNotes,
      });
      successMessage = 'Pagamento registrado com sucesso! O balanço foi atualizado.';
      isPaymentModalOpen = false;
      await loadBalance();
      setTimeout(() => (successMessage = ''), 4000);
    } catch (err: any) {
      error = err.message || 'Erro ao registrar pagamento.';
    } finally {
      isSubmittingPayment = false;
    }
  }

  function openConfigModal(user: UserBalanceDetail) {
    configUserId = user.user_id;
    configUserName = user.user_name;
    configPixKey = user.pix_key || '';
    configPixKeyType = (user.pix_key_type as any) || 'CPF';
    configPixCity = user.pix_city || 'SAO PAULO';
    configSplitWeight = user.split_weight || 1.0;
    isConfigModalOpen = true;
  }

  function closeConfigModal() {
    isConfigModalOpen = false;
  }

  async function submitConfig(e: Event) {
    e.preventDefault();
    if (!configUserId) return;
    if (configSplitWeight <= 0) {
      error = 'O peso de rateio deve ser maior que zero.';
      return;
    }

    isSubmittingConfig = true;
    error = '';
    try {
      await api.updateUserSplitConfig(configUserId, {
        pix_key: configPixKey.trim(),
        pix_key_type: configPixKeyType,
        pix_city: configPixCity.trim() || 'SAO PAULO',
        split_weight: configSplitWeight,
      });
      successMessage = `Preferências financeiras de "${configUserName}" atualizadas!`;
      isConfigModalOpen = false;
      await loadBalance();
      if (onuserupdated) onuserupdated();
      setTimeout(() => (successMessage = ''), 4000);
    } catch (err: any) {
      error = err.message || 'Erro ao atualizar preferências de Pix.';
    } finally {
      isSubmittingConfig = false;
    }
  }

  const usersCount = $derived(balanceData?.user_balances.length || 0);
  const pendingTransfers = $derived(balanceData?.suggested_transfers || []);
  const recentTransfers = $derived(balanceData?.recent_transfers || []);
  const totalSharedSpent = $derived(balanceData?.total_shared_spent || 0);
</script>

<div class="space-y-6">
  <!-- Feedback Messages -->
  {#if successMessage}
    <div class="p-3.5 rounded-xl bg-emerald-500/10 border border-emerald-500/30 text-emerald-300 text-xs flex items-center justify-between shadow-xs animate-in fade-in" aria-live="polite">
      <div class="flex items-center gap-2">
        <CheckCircle2 class="w-4 h-4 text-emerald-400 shrink-0" aria-hidden="true" />
        <span class="font-medium">{successMessage}</span>
      </div>
      <button onclick={() => (successMessage = '')} class="text-emerald-400 hover:text-emerald-200 cursor-pointer text-sm leading-none">&times;</button>
    </div>
  {/if}

  {#if error}
    <div class="p-3.5 rounded-xl bg-rose-500/10 border border-rose-500/30 text-rose-300 text-xs flex items-center justify-between shadow-xs animate-in fade-in" aria-live="polite">
      <div class="flex items-center gap-2">
        <AlertCircle class="w-4 h-4 text-rose-400 shrink-0" aria-hidden="true" />
        <span>{error}</span>
      </div>
      <button onclick={() => (error = '')} class="text-rose-400 hover:text-rose-200 cursor-pointer text-sm leading-none">&times;</button>
    </div>
  {/if}

  <!-- Header KPIs -->
  <div class="bg-[#0e131f] border border-[#1b2234] p-5 sm:p-6 rounded-2xl shadow-xs">
    <div class="flex flex-col sm:flex-row items-start sm:items-center justify-between gap-4">
      <div class="flex items-center gap-3">
        <div class="h-10 w-10 rounded-xl bg-emerald-500/10 border border-emerald-500/20 text-emerald-400 flex items-center justify-center shrink-0 shadow-sm shadow-emerald-500/5">
          <Wallet class="w-5 h-5" aria-hidden="true" />
        </div>
        <div>
          <div class="flex items-center gap-2">
            <h2 class="text-base sm:text-lg font-bold text-white tracking-tight">SplitWise Residencial & Conciliação Pix</h2>
            <span class="text-[10px] font-semibold bg-emerald-500/15 text-emerald-400 border border-emerald-500/30 px-2 py-0.5 rounded-full uppercase tracking-wider">
              Ledger Contínuo
            </span>
          </div>
          <p class="text-xs text-slate-400 mt-0.5">
            Apuração automática de compras compartilhadas, minimização de fluxo e liquidação instantânea via Pix
          </p>
        </div>
      </div>

      <div class="flex items-center gap-2 shrink-0">
        <button
          onclick={loadBalance}
          disabled={loading}
          class="px-3.5 py-2 rounded-xl bg-[#141b29] hover:bg-[#1b2438] border border-[#212c42] text-slate-200 text-xs font-medium flex items-center gap-2 transition-colors cursor-pointer focus:outline-none disabled:opacity-50"
          title="Recalcular balanços agora"
        >
          <RotateCcw class="w-3.5 h-3.5 {loading ? 'animate-spin text-emerald-400' : ''}" aria-hidden="true" />
          <span>Atualizar</span>
        </button>
      </div>
    </div>

    <!-- Summary Stats Bar -->
    <div class="grid grid-cols-1 sm:grid-cols-3 gap-3.5 mt-5 pt-5 border-t border-[#1b2234]">
      <div class="p-3.5 rounded-xl bg-[#090d16] border border-[#1b2234]">
        <span class="text-[11px] font-medium text-slate-400 block uppercase tracking-wider">Gasto Total Compartilhado</span>
        <div class="text-xl sm:text-2xl font-bold text-white mt-1 tabular-nums">
          R$ {totalSharedSpent.toLocaleString('pt-BR', { minimumFractionDigits: 2, maximumFractionDigits: 2 })}
        </div>
        <span class="text-[10px] text-slate-500 mt-0.5 block">Somatório de todas as compras comuns confirmadas</span>
      </div>

      <div class="p-3.5 rounded-xl bg-[#090d16] border border-[#1b2234]">
        <span class="text-[11px] font-medium text-slate-400 block uppercase tracking-wider">Moradores no Rateio</span>
        <div class="text-xl sm:text-2xl font-bold text-slate-200 mt-1 tabular-nums">
          {usersCount} {usersCount === 1 ? 'morador' : 'moradores'}
        </div>
        <span class="text-[10px] text-slate-500 mt-0.5 block">Divisão ponderada por pesos configuráveis</span>
      </div>

      <div class="p-3.5 rounded-xl bg-[#090d16] border border-[#1b2234]">
        <span class="text-[11px] font-medium text-slate-400 block uppercase tracking-wider">Status das Contas</span>
        <div class="text-xl sm:text-2xl font-bold mt-1 flex items-center gap-2">
          {#if pendingTransfers.length === 0}
            <span class="text-emerald-400 flex items-center gap-1.5 text-base sm:text-lg">
              <Sparkles class="w-4 h-4" aria-hidden="true" /> Equilibradas
            </span>
          {:else}
            <span class="text-amber-400 text-base sm:text-lg tabular-nums">
              {pendingTransfers.length} {pendingTransfers.length === 1 ? 'pendência' : 'pendências'}
            </span>
          {/if}
        </div>
        <span class="text-[10px] text-slate-500 mt-0.5 block">
          {pendingTransfers.length === 0 ? 'Ninguém deve nada na casa!' : 'Transferências otimizadas para zerar saldos'}
        </span>
      </div>
    </div>
  </div>

  <!-- Cards de Moradores e Balanço Líquido -->
  <div>
    <div class="flex items-center justify-between mb-3">
      <h3 class="text-xs sm:text-sm font-bold text-slate-200 uppercase tracking-wider flex items-center gap-2">
        <Users class="w-4 h-4 text-emerald-400" aria-hidden="true" />
        Balanço Líquido dos Moradores
      </h3>
      <span class="text-[11px] text-slate-500">Saldo = Pagou - Cota Justa + Transferências Pix</span>
    </div>

    {#if loading && !balanceData}
      <div class="p-8 text-center text-slate-500 bg-[#0e131f] border border-[#1b2234] rounded-2xl">
        <div class="w-6 h-6 border-2 border-emerald-500 border-t-transparent rounded-full animate-spin mx-auto mb-2"></div>
        <span class="text-xs">Carregando conciliação da casa…</span>
      </div>
    {:else if !balanceData || balanceData.user_balances.length === 0}
      <div class="p-8 text-center text-slate-500 bg-[#0e131f] border border-[#1b2234] rounded-2xl">
        <p class="text-xs">Nenhum morador ativo encontrado no sistema.</p>
      </div>
    {:else}
      <div class="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
        {#each balanceData.user_balances as ub (ub.user_id)}
          {@const isCreditor = ub.current_balance > 0.009}
          {@const isDebtor = ub.current_balance < -0.009}
          {@const isZero = !isCreditor && !isDebtor}

          <div class="bg-[#0e131f] border {isCreditor ? 'border-emerald-500/30' : isDebtor ? 'border-rose-500/30' : 'border-[#1b2234]'} p-4 rounded-2xl relative overflow-hidden flex flex-col justify-between shadow-xs">
            <!-- Glow lateral -->
            <div class="absolute top-0 right-0 w-24 h-24 {isCreditor ? 'bg-emerald-500/5' : isDebtor ? 'bg-rose-500/5' : 'bg-transparent'} blur-xl pointer-events-none"></div>

            <div>
              <!-- Morador Info -->
              <div class="flex items-center justify-between gap-3 mb-3">
                <div class="flex items-center gap-2.5">
                  <div class="h-9 w-9 rounded-xl {isCreditor ? 'bg-emerald-500/15 text-emerald-400 border border-emerald-500/30' : isDebtor ? 'bg-rose-500/15 text-rose-400 border border-rose-500/30' : 'bg-slate-800 text-slate-300 border border-slate-700'} font-bold text-xs flex items-center justify-center shrink-0">
                    {ub.user_name.substring(0, 2).toUpperCase()}
                  </div>
                  <div>
                    <h4 class="text-sm font-semibold text-white leading-tight">{ub.user_name}</h4>
                    <span class="text-[11px] text-slate-400">
                      Peso {ub.split_weight.toFixed(1)} &bull; <strong class="text-slate-300">{ub.share_percentage.toFixed(0)}% da casa</strong>
                    </span>
                  </div>
                </div>

                {#if auth.isAdmin || ub.user_id === auth.currentUser?.id}
                  <button
                    onclick={() => openConfigModal(ub)}
                    class="p-1.5 rounded-lg text-slate-400 hover:text-white hover:bg-[#182030] transition-colors cursor-pointer focus:outline-none"
                    title="Configurar Chave Pix & Peso"
                  >
                    <Settings class="w-3.5 h-3.5" aria-hidden="true" />
                  </button>
                {/if}
              </div>

              <!-- Métricas Detalhadas -->
              <div class="space-y-1.5 text-xs text-slate-300 bg-[#090d16] p-3 rounded-xl border border-[#1b2234] mb-3 font-mono">
                <div class="flex justify-between">
                  <span class="text-slate-400">Gastou em compras:</span>
                  <span class="font-medium text-slate-200">R$ {ub.total_paid.toFixed(2)}</span>
                </div>
                <div class="flex justify-between">
                  <span class="text-slate-400">Cota justa ({ub.share_percentage.toFixed(0)}%):</span>
                  <span class="font-medium text-slate-300">R$ {ub.fair_share.toFixed(2)}</span>
                </div>
                {#if Math.abs(ub.net_transfers) > 0.009}
                  <div class="flex justify-between border-t border-[#1b2234] pt-1 text-[11px]">
                    <span class="text-slate-500">Pix efetuados/recebidos:</span>
                    <span class="{ub.net_transfers > 0 ? 'text-emerald-400' : 'text-rose-400'}">
                      {ub.net_transfers > 0 ? '+' : ''}R$ {ub.net_transfers.toFixed(2)}
                    </span>
                  </div>
                {/if}
              </div>
            </div>

            <!-- Balanço Líquido e Chave Pix -->
            <div class="border-t border-[#1b2234] pt-3 flex items-center justify-between gap-2">
              <div>
                <span class="text-[10px] text-slate-400 block font-medium uppercase tracking-wider">Saldo Líquido</span>
                {#if isCreditor}
                  <span class="text-emerald-400 font-bold text-sm sm:text-base tabular-nums flex items-center gap-1">
                    + R$ {ub.current_balance.toFixed(2)}
                    <span class="text-[10px] font-normal text-emerald-500/80">(a receber)</span>
                  </span>
                {:else if isDebtor}
                  <span class="text-rose-400 font-bold text-sm sm:text-base tabular-nums flex items-center gap-1">
                    - R$ {Math.abs(ub.current_balance).toFixed(2)}
                    <span class="text-[10px] font-normal text-rose-500/80">(a pagar)</span>
                  </span>
                {:else}
                  <span class="text-slate-400 font-semibold text-sm tabular-nums">
                    R$ 0,00 <span class="text-[10px] font-normal text-slate-500">(quitado)</span>
                  </span>
                {/if}
              </div>

              <!-- Pix badge -->
              <div class="text-right">
                {#if ub.pix_key}
                  <span class="inline-flex items-center gap-1 text-[10px] font-medium text-emerald-400 bg-emerald-500/10 px-2 py-0.5 rounded-full border border-emerald-500/20" title="Chave: {ub.pix_key}">
                    <QrCode class="w-2.5 h-2.5" aria-hidden="true" />
                    Pix {ub.pix_key_type || 'OK'}
                  </span>
                {:else}
                  <button
                    onclick={() => openConfigModal(ub)}
                    class="text-[10px] text-amber-400 hover:text-amber-300 underline cursor-pointer focus:outline-none"
                  >
                    + Adicionar Pix
                  </button>
                {/if}
              </div>
            </div>
          </div>
        {/each}
      </div>
    {/if}
  </div>

  <!-- Transferências Recomendadas com QR Code Pix (Min-Cash-Flow) -->
  <div class="bg-[#0e131f] border border-[#1b2234] p-5 sm:p-6 rounded-2xl shadow-xs">
    <div class="flex items-center justify-between mb-4">
      <div class="flex items-center gap-2.5">
        <div class="h-8 w-8 rounded-lg bg-emerald-500/10 border border-emerald-500/20 text-emerald-400 flex items-center justify-center shrink-0">
          <DollarSign class="w-4 h-4" aria-hidden="true" />
        </div>
        <div>
          <h3 class="text-sm sm:text-base font-bold text-white tracking-tight">Transferências Diretas Recomendadas</h3>
          <p class="text-[11px] text-slate-400">Algoritmo de simplificação de dívidas com geração instantânea de Pix BR Code</p>
        </div>
      </div>
      {#if pendingTransfers.length > 0}
        <span class="text-xs font-semibold px-2.5 py-1 rounded-full bg-amber-500/15 text-amber-300 border border-amber-500/30">
          {pendingTransfers.length} {pendingTransfers.length === 1 ? 'pagamento sugerido' : 'pagamentos sugeridos'}
        </span>
      {/if}
    </div>

    {#if pendingTransfers.length === 0}
      <div class="p-8 text-center rounded-xl bg-[#090d16] border border-[#1b2234]">
        <div class="h-12 w-12 rounded-2xl bg-emerald-500/10 text-emerald-400 border border-emerald-500/20 flex items-center justify-center mx-auto mb-3 shadow-inner">
          <CheckCircle2 class="w-6 h-6 stroke-[2]" aria-hidden="true" />
        </div>
        <h4 class="text-sm font-semibold text-white">Nenhuma dívida pendente entre os moradores</h4>
        <p class="text-xs text-slate-400 max-w-md mx-auto mt-1">
          Todos os gastos compartilhados da casa estão perfeitamente equilibrados de acordo com os percentuais configurados.
        </p>
      </div>
    {:else}
      <div class="space-y-4">
        {#each pendingTransfers as st}
          <div class="p-4 sm:p-5 rounded-xl bg-[#090d16] border border-[#1b2234] hover:border-[#28354f] transition-all flex flex-col lg:flex-row items-start lg:items-center justify-between gap-5">
            <!-- Relação de Pagamento -->
            <div class="space-y-2">
              <div class="flex items-center gap-2 sm:gap-3 flex-wrap">
                <span class="px-2.5 py-1 rounded-lg bg-rose-500/15 text-rose-300 border border-rose-500/30 font-semibold text-xs flex items-center gap-1.5">
                  <span class="w-1.5 h-1.5 rounded-full bg-rose-400"></span>
                  {st.from_user_name}
                </span>

                <div class="flex items-center text-slate-500 gap-1 text-xs font-mono">
                  <span>deve pagar</span>
                  <ArrowRight class="w-3.5 h-3.5 text-emerald-400" aria-hidden="true" />
                </div>

                <span class="px-2.5 py-1 rounded-lg bg-emerald-500/15 text-emerald-300 border border-emerald-500/30 font-semibold text-xs flex items-center gap-1.5">
                  <span class="w-1.5 h-1.5 rounded-full bg-emerald-400"></span>
                  {st.to_user_name}
                </span>
              </div>

              <!-- Valor em Destaque -->
              <div class="text-2xl sm:text-3xl font-extrabold text-white tracking-tight tabular-nums">
                R$ {st.amount.toLocaleString('pt-BR', { minimumFractionDigits: 2, maximumFractionDigits: 2 })}
              </div>

              {#if st.pix_payload}
                <!-- Pix Copia e Cola Preview -->
                <div class="flex items-center gap-2 pt-1">
                  <div class="max-w-[280px] sm:max-w-md px-2.5 py-1 rounded-md bg-[#0e131f] border border-[#1b2234] text-[11px] font-mono text-slate-400 truncate select-all">
                    {st.pix_payload}
                  </div>
                  <button
                    onclick={() => handleCopyPix(st.pix_payload)}
                    class="px-2.5 py-1 rounded-md bg-emerald-500/15 hover:bg-emerald-500/25 border border-emerald-500/30 text-emerald-400 text-xs font-semibold flex items-center gap-1.5 transition-colors cursor-pointer focus:outline-none"
                    title="Copiar código Pix"
                  >
                    {#if copiedPayload === st.pix_payload}
                      <Check class="w-3 h-3 text-emerald-400" aria-hidden="true" />
                      <span>Copiado!</span>
                    {:else}
                      <Copy class="w-3 h-3" aria-hidden="true" />
                      <span>Copiar Pix</span>
                    {/if}
                  </button>
                </div>
              {:else if st.pix_key}
                <div class="text-xs text-slate-400">
                  Chave Pix ({st.pix_key_type}): <code class="text-slate-200 font-mono px-1.5 py-0.5 bg-slate-900 rounded">{st.pix_key}</code>
                </div>
              {:else}
                <p class="text-xs text-amber-400/90 flex items-center gap-1">
                  <AlertCircle class="w-3.5 h-3.5 shrink-0" aria-hidden="true" />
                  {st.to_user_name} ainda não cadastrou a chave Pix no perfil.
                </p>
              {/if}
            </div>

            <!-- Ações e QR Code Renderizado -->
            <div class="flex items-center gap-4 shrink-0 w-full lg:w-auto justify-between lg:justify-end border-t lg:border-t-0 pt-3 lg:pt-0 border-[#1b2234]">
              {#if st.pix_payload}
                <!-- Miniatura do QR Code gerado em SVG puro -->
                <button
                  type="button"
                  onclick={() => (zoomedQrTransfer = st)}
                  class="p-2 rounded-xl bg-white cursor-pointer hover:ring-2 hover:ring-emerald-400 transition-all shadow-sm focus:outline-none"
                  title="Clique para ampliar o QR Code"
                  aria-label={`Ampliar QR Code Pix de ${formatCurrencyBR(st.amount)} para ${st.to_user_name}`}
                >
                  {@html generateQRCodeSVG(st.pix_payload, { size: 76, margin: 1, color: '#000000', backgroundColor: '#ffffff', decorative: true })}
                </button>
              {/if}

              <div class="flex flex-col gap-2">
                <button
                  onclick={() => openPaymentModal(st)}
                  class="px-4 py-2.5 rounded-xl bg-emerald-500 hover:bg-emerald-400 text-slate-950 font-bold text-xs flex items-center justify-center gap-2 shadow-sm transition-colors cursor-pointer focus:outline-none"
                >
                  <CheckCircle2 class="w-4 h-4" aria-hidden="true" />
                  <span>Registrar Pagamento</span>
                </button>

                {#if st.pix_payload}
                  <button
                    onclick={() => (zoomedQrTransfer = st)}
                    class="px-4 py-1.5 rounded-xl bg-[#141b29] hover:bg-[#1b2438] border border-[#212c42] text-slate-300 text-xs font-medium flex items-center justify-center gap-1.5 transition-colors cursor-pointer focus:outline-none"
                  >
                    <QrCode class="w-3.5 h-3.5" aria-hidden="true" />
                    <span>Ver QR Code Grande</span>
                  </button>
                {/if}
              </div>
            </div>
          </div>
        {/each}
      </div>
    {/if}
  </div>

  <!-- Histórico de Transferências Recentes -->
  {#if recentTransfers.length > 0}
    <div class="bg-[#0e131f] border border-[#1b2234] p-5 sm:p-6 rounded-2xl shadow-xs">
      <h3 class="text-xs sm:text-sm font-bold text-slate-200 uppercase tracking-wider flex items-center gap-2 mb-4">
        <History class="w-4 h-4 text-emerald-400" aria-hidden="true" />
        Histórico de Pagamentos e Quitações
      </h3>

      <div class="overflow-x-auto">
        <table class="w-full text-xs text-left">
          <thead class="text-[11px] text-slate-400 uppercase tracking-wider bg-[#090d16] border-y border-[#1b2234]">
            <tr>
              <th scope="col" class="py-2.5 px-3">Data</th>
              <th scope="col" class="py-2.5 px-3">Pagador</th>
              <th scope="col" class="py-2.5 px-3">Recebedor</th>
              <th scope="col" class="py-2.5 px-3">Valor</th>
              <th scope="col" class="py-2.5 px-3">Método</th>
              <th scope="col" class="py-2.5 px-3">Observação</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-[#1b2234]">
            {#each recentTransfers as rt}
              <tr class="hover:bg-[#121824] transition-colors">
                <td class="py-2.5 px-3 text-slate-400 whitespace-nowrap tabular-nums">
                  {formatDateBR(rt.transferred_at)}
                </td>
                <td class="py-2.5 px-3 font-medium text-white whitespace-nowrap">
                  {rt.from_user_name}
                </td>
                <td class="py-2.5 px-3 font-medium text-emerald-400 whitespace-nowrap">
                  {rt.to_user_name}
                </td>
                <td class="py-2.5 px-3 font-bold text-white whitespace-nowrap tabular-nums">
                  R$ {rt.amount.toFixed(2)}
                </td>
                <td class="py-2.5 px-3 text-slate-300 whitespace-nowrap">
                  <span class="px-2 py-0.5 rounded bg-[#141b29] text-[10px] font-mono border border-[#212c42]">
                    {rt.payment_method}
                  </span>
                </td>
                <td class="py-2.5 px-3 text-slate-400 text-[11px] max-w-xs truncate">
                  {rt.notes || '-'}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    </div>
  {/if}
</div>

<!-- Modal 1: Confirmar Pagamento Efetuado -->
{#if isPaymentModalOpen}
  <div class="fixed inset-0 z-50 bg-black/75 backdrop-blur-sm flex items-center justify-center p-4">
    <div class="bg-[#0e131f] border border-[#1b2234] rounded-2xl max-w-md w-full p-6 shadow-2xl relative animate-in zoom-in-95">
      <button
        onclick={closePaymentModal}
        class="absolute top-4 right-4 text-slate-400 hover:text-white p-1 rounded-lg focus:outline-none"
        aria-label="Fechar modal"
      >
        <X class="w-4 h-4" aria-hidden="true" />
      </button>

      <div class="flex items-center gap-2.5 mb-4">
        <div class="h-9 w-9 rounded-xl bg-emerald-500/10 text-emerald-400 border border-emerald-500/20 flex items-center justify-center shrink-0">
          <CreditCard class="w-4 h-4" aria-hidden="true" />
        </div>
        <div>
          <h3 class="text-sm sm:text-base font-bold text-white">Registrar Pagamento</h3>
          <p class="text-[11px] text-slate-400">Abater a transferência e equilibrar os saldos</p>
        </div>
      </div>

      <form onsubmit={submitPayment} class="space-y-4">
        <div class="grid grid-cols-2 gap-3">
          <div>
            <label for="pay-from" class="block text-xs font-semibold text-slate-300 mb-1">Quem pagou (Devedor)</label>
            <select
              id="pay-from"
              bind:value={paymentFromUserId}
              class="w-full px-3 py-2 bg-[#090d16] border border-[#1b2234] rounded-xl text-slate-100 text-xs focus:outline-none"
            >
              {#if balanceData}
                {#each balanceData.user_balances as u}
                  <option value={u.user_id}>{u.user_name}</option>
                {/each}
              {/if}
            </select>
          </div>

          <div>
            <label for="pay-to" class="block text-xs font-semibold text-slate-300 mb-1">Quem recebeu (Credor)</label>
            <select
              id="pay-to"
              bind:value={paymentToUserId}
              class="w-full px-3 py-2 bg-[#090d16] border border-[#1b2234] rounded-xl text-slate-100 text-xs focus:outline-none"
            >
              {#if balanceData}
                {#each balanceData.user_balances as u}
                  <option value={u.user_id}>{u.user_name}</option>
                {/each}
              {/if}
            </select>
          </div>
        </div>

        <div>
          <label for="pay-amount" class="block text-xs font-semibold text-slate-300 mb-1">Valor Transferido (R$) *</label>
          <input
            id="pay-amount"
            type="number"
            step="0.01"
            min="0.01"
            bind:value={paymentAmount}
            class="w-full px-3 py-2.5 bg-[#090d16] border border-[#1b2234] rounded-xl text-white text-base font-bold tabular-nums focus:outline-none focus:border-emerald-500"
          />
        </div>

        <div class="grid grid-cols-2 gap-3">
          <div>
            <label for="pay-method" class="block text-xs font-semibold text-slate-300 mb-1">Forma de Pagamento</label>
            <select
              id="pay-method"
              bind:value={paymentMethod}
              class="w-full px-3 py-2 bg-[#090d16] border border-[#1b2234] rounded-xl text-slate-100 text-xs focus:outline-none"
            >
              <option value="PIX">Pix</option>
              <option value="DINHEIRO">Dinheiro</option>
              <option value="TRANSFERENCIA">TED/DOC</option>
              <option value="OUTRO">Outro</option>
            </select>
          </div>

          <div>
            <label for="pay-notes" class="block text-xs font-semibold text-slate-300 mb-1">Observação</label>
            <input
              id="pay-notes"
              type="text"
              bind:value={paymentNotes}
              placeholder="Ex: Pago pelo app Nubank"
              class="w-full px-3 py-2 bg-[#090d16] border border-[#1b2234] rounded-xl text-slate-100 text-xs focus:outline-none"
            />
          </div>
        </div>

        <div class="pt-3 flex justify-end gap-2 border-t border-[#1b2234]">
          <button
            type="button"
            onclick={closePaymentModal}
            class="px-4 py-2 rounded-xl text-slate-400 hover:text-white text-xs font-medium cursor-pointer"
          >
            Cancelar
          </button>
          <button
            type="submit"
            disabled={isSubmittingPayment}
            class="px-5 py-2.5 rounded-xl bg-emerald-500 hover:bg-emerald-400 text-slate-950 font-bold text-xs flex items-center gap-1.5 shadow-sm transition-colors cursor-pointer disabled:opacity-50"
          >
            {#if isSubmittingPayment}
              <div class="w-3.5 h-3.5 border-2 border-slate-950 border-t-transparent rounded-full animate-spin"></div>
              <span>Salvando…</span>
            {:else}
              <Check class="w-4 h-4" aria-hidden="true" />
              <span>Confirmar Pagamento</span>
            {/if}
          </button>
        </div>
      </form>
    </div>
  </div>
{/if}

<!-- Modal 2: Configurar Chave Pix & Peso de Rateio do Morador -->
{#if isConfigModalOpen}
  <div class="fixed inset-0 z-50 bg-black/75 backdrop-blur-sm flex items-center justify-center p-4">
    <div class="bg-[#0e131f] border border-[#1b2234] rounded-2xl max-w-md w-full p-6 shadow-2xl relative animate-in zoom-in-95">
      <button
        onclick={closeConfigModal}
        class="absolute top-4 right-4 text-slate-400 hover:text-white p-1 rounded-lg focus:outline-none"
        aria-label="Fechar modal"
      >
        <X class="w-4 h-4" aria-hidden="true" />
      </button>

      <div class="flex items-center gap-2.5 mb-4">
        <div class="h-9 w-9 rounded-xl bg-emerald-500/10 text-emerald-400 border border-emerald-500/20 flex items-center justify-center shrink-0">
          <Settings class="w-4 h-4" aria-hidden="true" />
        </div>
        <div>
          <h3 class="text-sm sm:text-base font-bold text-white">Preferências Financeiras: {configUserName}</h3>
          <p class="text-[11px] text-slate-400">Chave Pix para recebimento e peso na divisão de gastos</p>
        </div>
      </div>

      <form onsubmit={submitConfig} class="space-y-4">
        <div class="grid grid-cols-3 gap-2">
          <div>
            <label for="cfg-pixtype" class="block text-xs font-semibold text-slate-300 mb-1">Tipo da Chave</label>
            <select
              id="cfg-pixtype"
              bind:value={configPixKeyType}
              class="w-full px-2.5 py-2 bg-[#090d16] border border-[#1b2234] rounded-xl text-slate-100 text-xs focus:outline-none"
            >
              <option value="CPF">CPF</option>
              <option value="EMAIL">E-mail</option>
              <option value="PHONE">Celular</option>
              <option value="EVP">Aleatória (EVP)</option>
            </select>
          </div>

          <div class="col-span-2">
            <label for="cfg-pixkey" class="block text-xs font-semibold text-slate-300 mb-1">Chave Pix</label>
            <input
              id="cfg-pixkey"
              type="text"
              bind:value={configPixKey}
              placeholder={configPixKeyType === 'CPF' ? 'Ex: 12345678900' : configPixKeyType === 'EMAIL' ? 'Ex: usuario@banco.com' : 'Ex: +5511999999999'}
              class="w-full px-3 py-2 bg-[#090d16] border border-[#1b2234] rounded-xl text-slate-100 text-xs font-mono focus:outline-none focus:border-emerald-500"
            />
          </div>
        </div>

        <div class="grid grid-cols-2 gap-3">
          <div>
            <label for="cfg-city" class="block text-xs font-semibold text-slate-300 mb-1">Cidade do Titular</label>
            <input
              id="cfg-city"
              type="text"
              maxlength="15"
              bind:value={configPixCity}
              placeholder="SAO PAULO"
              class="w-full px-3 py-2 bg-[#090d16] border border-[#1b2234] rounded-xl text-slate-100 text-xs uppercase focus:outline-none"
            />
          </div>

          <div>
            <label for="cfg-weight" class="block text-xs font-semibold text-slate-300 mb-1">Peso de Rateio *</label>
            <input
              id="cfg-weight"
              type="number"
              step="0.1"
              min="0.1"
              max="10.0"
              bind:value={configSplitWeight}
              class="w-full px-3 py-2 bg-[#090d16] border border-[#1b2234] rounded-xl text-slate-100 text-xs font-bold tabular-nums focus:outline-none"
            />
          </div>
        </div>

        <div class="p-3 rounded-xl bg-[#090d16] border border-[#1b2234] text-[11px] text-slate-400">
          💡 <strong class="text-slate-300">Dica de divisão:</strong> Se todos os moradores tiverem peso 1.0, o racha é 50%/50% (ou 1/N). Para dividir 60%/40%, defina peso 1.5 para o primeiro e 1.0 para o segundo.
        </div>

        <div class="pt-3 flex justify-end gap-2 border-t border-[#1b2234]">
          <button
            type="button"
            onclick={closeConfigModal}
            class="px-4 py-2 rounded-xl text-slate-400 hover:text-white text-xs font-medium cursor-pointer"
          >
            Cancelar
          </button>
          <button
            type="submit"
            disabled={isSubmittingConfig}
            class="px-5 py-2.5 rounded-xl bg-emerald-500 hover:bg-emerald-400 text-slate-950 font-bold text-xs flex items-center gap-1.5 shadow-sm transition-colors cursor-pointer disabled:opacity-50"
          >
            {#if isSubmittingConfig}
              <div class="w-3.5 h-3.5 border-2 border-slate-950 border-t-transparent rounded-full animate-spin"></div>
              <span>Salvando…</span>
            {:else}
              <Check class="w-4 h-4" aria-hidden="true" />
              <span>Salvar Preferências</span>
            {/if}
          </button>
        </div>
      </form>
    </div>
  </div>
{/if}

<!-- Modal 3: Zoom / Ampliação do QR Code Pix -->
{#if zoomedQrTransfer}
  <div class="fixed inset-0 z-50 bg-black/80 backdrop-blur-md flex items-center justify-center p-4">
    <div class="bg-[#0e131f] border border-[#1b2234] rounded-2xl max-w-sm w-full p-6 shadow-2xl relative text-center animate-in zoom-in-95">
      <button
        onclick={() => (zoomedQrTransfer = null)}
        class="absolute top-4 right-4 text-slate-400 hover:text-white p-1 rounded-lg focus:outline-none"
        aria-label="Fechar QR Code ampliado"
      >
        <X class="w-5 h-5" aria-hidden="true" />
      </button>

      <div class="mb-4">
        <span class="text-xs font-semibold text-emerald-400 uppercase tracking-wider block">QR Code Pix Bacen</span>
        <h3 class="text-lg font-bold text-white mt-1">R$ {zoomedQrTransfer.amount.toFixed(2)}</h3>
        <p class="text-xs text-slate-400">Destinatário: <strong class="text-white">{zoomedQrTransfer.to_user_name}</strong></p>
      </div>

      <!-- QR Code Grande -->
      <div class="p-3 bg-white rounded-2xl inline-block shadow-xl mx-auto mb-4">
        {@html generateQRCodeSVG(zoomedQrTransfer.pix_payload, {
          size: 280,
          margin: 4,
          color: '#000000',
          backgroundColor: '#ffffff',
          alt: `QR Code Pix de ${formatCurrencyBR(zoomedQrTransfer.amount)} para ${zoomedQrTransfer.to_user_name}. Escaneie com o aplicativo do seu banco para efetuar o pagamento.`
        })}
      </div>

      <div class="space-y-2">
        <button
          onclick={() => handleCopyPix(zoomedQrTransfer?.pix_payload || '')}
          class="w-full py-2.5 rounded-xl bg-emerald-500 hover:bg-emerald-400 text-slate-950 font-bold text-xs flex items-center justify-center gap-2 shadow-sm transition-colors cursor-pointer"
        >
          {#if copiedPayload === zoomedQrTransfer.pix_payload}
            <Check class="w-4 h-4" aria-hidden="true" />
            <span>Chave Copiada!</span>
          {:else}
            <Copy class="w-4 h-4" aria-hidden="true" />
            <span>Copiar Pix Copia e Cola</span>
          {/if}
        </button>

        <button
          onclick={() => (zoomedQrTransfer = null)}
          class="w-full py-2 rounded-xl text-slate-400 hover:text-white text-xs font-medium cursor-pointer"
        >
          Voltar
        </button>
      </div>
    </div>
  </div>
{/if}
