<script lang="ts">
  import type { Purchase, Store, User } from '../types';
  import {
    ReceiptText,
    Calendar,
    Store as StoreIcon,
    User as UserIcon,
    FileText,
    CheckCircle2,
    Clock,
    X,
    Eye,
    Edit3,
    ShieldCheck,
    Trash2,
    AlertTriangle,
    Loader2
  } from '@lucide/svelte';
  import { api } from '../lib/api';
  import { untrack } from 'svelte';
  import { auth } from '../lib/auth.svelte';
  import { formatDateBR } from '../lib/date';

  interface Props {
    stores: Store[];
    users: User[];
    // Incrementado pelo App após criar/editar/excluir para recarregar a primeira página
    reloadKey: number;
    onrefresh: () => void;
    oneditpurchase?: (purchase: Purchase) => void;
    ondeletepurchase?: (message?: string) => void;
  }

  let { stores, users, reloadKey, onrefresh, oneditpurchase, ondeletepurchase }: Props = $props();

  const PAGE_SIZE = 20;

  const storeList = $derived(stores ?? []);
  const userList = $derived(users ?? []);

  let filterStatus = $state<'ALL' | 'CONFIRMED' | 'DRAFT'>('ALL');
  let selectedPurchase = $state<Purchase | null>(null);
  let loadingDetails = $state(false);

  // Páginas carregadas do servidor, já filtradas por status
  let filteredList = $state<Purchase[]>([]);
  let loading = $state(true);
  let loadingMore = $state(false);
  let hasMore = $state(false);
  let loadError = $state('');

  let controller: AbortController | null = null;
  async function loadPage(reset: boolean) {
    controller?.abort(); // descarta resposta de filtro anterior
    const ctrl = (controller = new AbortController());
    if (reset) loading = true;
    else loadingMore = true;
    loadError = '';
    try {
      const page = await api.getPurchases(
        PAGE_SIZE,
        reset ? 0 : filteredList.length,
        filterStatus === 'ALL' ? '' : filterStatus,
        ctrl.signal
      );
      if (ctrl.signal.aborted) return;
      filteredList = reset ? page : [...filteredList, ...page];
      hasMore = page.length === PAGE_SIZE;
    } catch (err: any) {
      if (ctrl.signal.aborted) return;
      if (reset) filteredList = [];
      loadError = err.message || 'Falha ao carregar compras.';
    } finally {
      if (controller === ctrl) {
        loading = false;
        loadingMore = false;
      }
    }
  }

  function loadMore() {
    if (!loading && !loadingMore && hasMore) loadPage(false);
  }

  // Recarrega a primeira página ao montar, ao trocar o filtro ou quando o App pede
  $effect(() => {
    void [filterStatus, reloadKey];
    untrack(() => loadPage(true));
  });

  const liveStatus = $derived(
    loading
      ? 'Carregando compras…'
      : loadingMore
        ? 'Carregando mais compras…'
        : `${filteredList.length} ${filteredList.length === 1 ? 'compra carregada' : 'compras carregadas'}${hasMore ? '' : ', fim da lista'}.`
  );

  function getStoreName(storeId: string): string {
    const s = storeList.find(x => x.id === storeId);
    return s?.name || 'Estabelecimento';
  }

  function getUserName(userId: string): string {
    const u = userList.find(x => x.id === userId);
    return u?.name || 'Não atribuído';
  }

  function formatDate(iso: string): string {
    return formatDateBR(iso);
  }

  function formatBRL(val: number): string {
    return new Intl.NumberFormat('pt-BR', { style: 'currency', currency: 'BRL' }).format(val);
  }

  async function openDetails(p: Purchase) {
    loadingDetails = true;
    try {
      const full = await api.getPurchase(p.id);
      selectedPurchase = full;
    } catch {
      selectedPurchase = p;
    } finally {
      loadingDetails = false;
    }
  }

  async function triggerEdit(p: Purchase) {
    if (!auth.isAdmin && p.status !== 'DRAFT') return;
    if (selectedPurchase) {
      selectedPurchase = null;
    }
    if (!p.items || p.items.length === 0) {
      loadingDetails = true;
      try {
        const full = await api.getPurchase(p.id);
        oneditpurchase?.(full);
      } catch (err) {
        console.error('Falha ao carregar compra completa para edição:', err);
        oneditpurchase?.(p);
      } finally {
        loadingDetails = false;
      }
    } else {
      oneditpurchase?.(p);
    }
  }

  // --- Exclusão de Compra (Exclusivo Administrador) ---
  let purchaseToDelete = $state<Purchase | null>(null);
  let isDeletingPurchase = $state(false);

  // --- Exclusão de Item Individual (Exclusivo Administrador) ---
  interface ItemDeletionTarget {
    purchaseId: string;
    itemId: string;
    rawDescription: string;
    totalPrice: number;
  }
  let itemToDelete = $state<ItemDeletionTarget | null>(null);
  let isDeletingItem = $state(false);

  // Feedback de ações
  let actionFeedback = $state<{ type: 'success' | 'error'; message: string } | null>(null);

  function promptDeletePurchase(p: Purchase) {
    if (!auth.isAdmin) {
      actionFeedback = { type: 'error', message: 'Apenas administradores podem excluir compras do sistema.' };
      return;
    }
    actionFeedback = null;
    purchaseToDelete = p;
  }

  async function confirmDeletePurchase() {
    if (!auth.isAdmin || !purchaseToDelete) return;
    isDeletingPurchase = true;
    actionFeedback = null;
    try {
      await api.deletePurchase(purchaseToDelete.id);
      const storeName = getStoreName(purchaseToDelete.store_id);
      const dateStr = formatDate(purchaseToDelete.purchased_at);
      const totalStr = formatBRL(purchaseToDelete.total_amount);

      if (selectedPurchase?.id === purchaseToDelete.id) {
        selectedPurchase = null;
      }
      const deletedId = purchaseToDelete.id;
      purchaseToDelete = null;

      const successMsg = `Compra de ${storeName} (${dateStr}) de ${totalStr} excluída com sucesso!`;
      actionFeedback = { type: 'success', message: successMsg };
      setTimeout(() => {
        if (actionFeedback?.type === 'success') actionFeedback = null;
      }, 5000);

      ondeletepurchase?.(successMsg);
      onrefresh();
    } catch (err: any) {
      console.error('Falha ao excluir compra:', err);
      actionFeedback = { type: 'error', message: err.message || 'Falha ao excluir compra.' };
    } finally {
      isDeletingPurchase = false;
    }
  }

  function promptDeleteItem(purchaseId: string, item: { id?: string; raw_description: string; total_price: number }) {
    if (!auth.isAdmin) {
      actionFeedback = { type: 'error', message: 'Apenas administradores podem excluir itens de compras.' };
      return;
    }
    if (!item.id) {
      actionFeedback = { type: 'error', message: 'Item sem identificador válido para exclusão.' };
      return;
    }
    actionFeedback = null;
    itemToDelete = {
      purchaseId,
      itemId: item.id,
      rawDescription: item.raw_description,
      totalPrice: item.total_price,
    };
  }

  async function confirmDeleteItem() {
    if (!auth.isAdmin || !itemToDelete) return;
    isDeletingItem = true;
    actionFeedback = null;
    try {
      const res = await api.deletePurchaseItem(itemToDelete.purchaseId, itemToDelete.itemId);
      if (selectedPurchase && selectedPurchase.id === itemToDelete.purchaseId) {
        selectedPurchase = res.purchase;
      }
      const itemDesc = itemToDelete.rawDescription;
      itemToDelete = null;

      actionFeedback = { type: 'success', message: `Item "${itemDesc}" removido com sucesso!` };
      setTimeout(() => {
        if (actionFeedback?.type === 'success') actionFeedback = null;
      }, 5000);

      onrefresh();
    } catch (err: any) {
      console.error('Falha ao excluir item da compra:', err);
      actionFeedback = { type: 'error', message: err.message || 'Falha ao excluir item da compra.' };
    } finally {
      isDeletingItem = false;
    }
  }
</script>

<div class="space-y-6">
  {#if actionFeedback}
    <div
      class="p-3.5 rounded-xl border flex items-center justify-between gap-3 text-xs sm:text-sm animate-fade-in {actionFeedback.type === 'success' ? 'bg-emerald-950/40 border-emerald-800/50 text-emerald-300' : 'bg-rose-950/40 border-rose-800/50 text-rose-300'}"
      role="alert"
    >
      <div class="flex items-center gap-2.5">
        {#if actionFeedback.type === 'success'}
          <CheckCircle2 class="w-4 h-4 text-emerald-400 shrink-0" aria-hidden="true" />
        {:else}
          <AlertTriangle class="w-4 h-4 text-rose-400 shrink-0" aria-hidden="true" />
        {/if}
        <span>{actionFeedback.message}</span>
      </div>
      <button
        onclick={() => actionFeedback = null}
        class="text-slate-400 hover:text-white p-1 rounded-md transition-colors cursor-pointer"
        aria-label="Fechar notificação"
      >
        <X class="w-3.5 h-3.5" aria-hidden="true" />
      </button>
    </div>
  {/if}

  <!-- Controls bar -->
  <div class="flex flex-col sm:flex-row sm:items-center justify-between gap-4 bg-[#0e131f] border border-[#1b2234] p-4 sm:p-5 rounded-xl">
    <div>
      <div class="flex items-center gap-2">
        <h2 class="text-base sm:text-lg font-semibold text-white flex items-center gap-2">
          <ReceiptText class="w-4 h-4 text-emerald-400" aria-hidden="true" />
          Histórico Geral de Compras
        </h2>
        {#if auth.isAdmin}
          <span class="inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-[10px] font-semibold bg-amber-500/10 text-amber-300 border border-amber-500/20" title="Como Administrador, você possui permissão para editar notas fiscais salvas e excluir compras ou itens">
            <ShieldCheck class="w-3 h-3 text-amber-400" aria-hidden="true" />
            Gerenciamento Admin Ativo
          </span>
        {/if}
      </div>
      <p class="text-xs text-slate-400 mt-0.5">
        Notas fiscais, cupons e compras manuais registradas na residência
      </p>
    </div>

    <!-- Filter Buttons -->
    <div class="flex items-center gap-1 bg-[#090d16] p-1 rounded-lg border border-[#1b2234] text-xs font-medium self-start sm:self-auto" role="group" aria-label="Filtrar por status da compra">
      <button
        onclick={() => filterStatus = 'ALL'}
        class="px-3 py-1.5 rounded-md transition-all cursor-pointer focus:outline-none focus-visible:ring-1 focus-visible:ring-emerald-400 {filterStatus === 'ALL' ? 'bg-[#182030] text-emerald-400 shadow-sm border border-[#26334d]' : 'text-slate-400 hover:text-slate-200'}"
      >
        Todas
      </button>
      <button
        onclick={() => filterStatus = 'CONFIRMED'}
        class="px-3 py-1.5 rounded-md transition-all cursor-pointer focus:outline-none focus-visible:ring-1 focus-visible:ring-emerald-400 {filterStatus === 'CONFIRMED' ? 'bg-[#182030] text-emerald-400 shadow-sm border border-[#26334d]' : 'text-slate-400 hover:text-slate-200'}"
      >
        Confirmadas
      </button>
      <button
        onclick={() => filterStatus = 'DRAFT'}
        class="px-3 py-1.5 rounded-md transition-all cursor-pointer focus:outline-none focus-visible:ring-1 focus-visible:ring-emerald-400 {filterStatus === 'DRAFT' ? 'bg-[#182030] text-amber-400 shadow-sm border border-[#26334d]' : 'text-slate-400 hover:text-slate-200'}"
      >
        Rascunhos
      </button>
    </div>
  </div>

  {#if loadError}
    <div role="alert" class="p-3.5 rounded-lg bg-rose-500/10 border border-rose-500/25 text-rose-300 text-xs flex items-center justify-between gap-2">
      <div class="flex items-center gap-2">
        <AlertTriangle class="w-4 h-4 shrink-0" aria-hidden="true" />
        <span>{loadError}</span>
      </div>
      <button
        type="button"
        onclick={() => loadPage(filteredList.length === 0)}
        class="underline font-medium hover:text-white cursor-pointer focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-rose-400 rounded px-1"
      >
        Tentar novamente
      </button>
    </div>
  {/if}

  <!-- Table Container -->
  <p class="sr-only" aria-live="polite">{liveStatus}</p>
  <div id="purchase-results" class="bg-[#0e131f] border border-[#1b2234] rounded-xl overflow-hidden shadow-xs">
    {#if loading}
      <div class="p-8 space-y-4">
        <div class="h-6 bg-[#182030] rounded animate-pulse w-1/4"></div>
        <div class="h-10 bg-[#182030] rounded animate-pulse w-full"></div>
        <div class="h-10 bg-[#182030] rounded animate-pulse w-full"></div>
      </div>
    {:else if filteredList.length === 0 && loadError}
      <!-- erro inicial: o aviso acima já oferece "Tentar novamente" -->
    {:else if filteredList.length === 0}
      <div class="p-12 text-center text-slate-400">
        <ReceiptText class="w-10 h-10 text-slate-600 mx-auto mb-3" aria-hidden="true" />
        <p class="font-semibold text-slate-300">Nenhuma compra encontrada</p>
        <p class="text-xs text-slate-500 mt-1 max-w-sm mx-auto">
          {filterStatus === 'ALL' ? 'Nenhuma compra foi registrada no sistema ainda. Clique em "Nova Compra" no topo para começar.' : 'Nenhuma compra corresponde ao filtro selecionado.'}
        </p>
      </div>
    {:else}
      <div class="overflow-x-auto">
        <table class="w-full text-left text-xs sm:text-sm text-slate-300">
          <thead class="text-xs font-medium bg-[#090d16] text-slate-400 border-b border-[#1b2234]">
            <tr>
              <th class="px-5 py-3"><div class="flex items-center gap-1.5"><Calendar class="w-3.5 h-3.5" aria-hidden="true" /> Data</div></th>
              <th class="px-5 py-3"><div class="flex items-center gap-1.5"><StoreIcon class="w-3.5 h-3.5" aria-hidden="true" /> Estabelecimento</div></th>
              <th class="px-5 py-3"><div class="flex items-center gap-1.5"><UserIcon class="w-3.5 h-3.5" aria-hidden="true" /> Comprador</div></th>
              <th class="px-5 py-3">Origem</th>
              <th class="px-5 py-3">Status</th>
              <th class="px-5 py-3 text-right">Valor Total</th>
              <th class="px-5 py-3 text-center">Ações</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-[#182030]">
            {#each filteredList as p (p.id)}
              <tr class="hover:bg-[#131926] transition-colors">
                <td class="px-5 py-3.5 font-medium text-slate-300 whitespace-nowrap font-mono tabular-nums">
                  {formatDate(p.purchased_at)}
                </td>
                <td class="px-5 py-3.5 font-medium text-white whitespace-nowrap">
                  {getStoreName(p.store_id)}
                </td>
                <td class="px-5 py-3.5 whitespace-nowrap">
                  <span class="inline-flex items-center px-2 py-0.5 rounded-md text-xs font-medium bg-[#141b29] text-slate-300 border border-[#212c42]">
                    {getUserName(p.user_id)}
                  </span>
                </td>
                <td class="px-5 py-3.5 whitespace-nowrap">
                  {#if p.origin === 'TELEGRAM'}
                    <span class="inline-flex items-center gap-1.5 px-2 py-0.5 rounded-md text-xs font-medium bg-sky-500/10 text-sky-400 border border-sky-500/20">
                      Telegram
                    </span>
                  {:else if p.origin === 'LLM' || p.origin === 'LLM_UPLOAD'}
                    <span class="inline-flex items-center gap-1.5 px-2 py-0.5 rounded-md text-xs font-medium bg-slate-800 text-slate-300 border border-slate-700">
                      <FileText class="w-3 h-3 text-slate-400" aria-hidden="true" /> Foto / Documento
                    </span>
                  {:else if p.origin === 'VOICE'}
                    <span class="inline-flex items-center gap-1.5 px-2 py-0.5 rounded-md text-xs font-medium bg-purple-500/10 text-purple-400 border border-purple-500/20">
                      Áudio / Voz
                    </span>
                  {:else if p.origin === 'SEFAZ'}
                    <span class="inline-flex items-center gap-1 px-2 py-0.5 rounded-md text-xs font-medium bg-blue-500/10 text-blue-400 border border-blue-500/20">
                      NFC-e SEFAZ
                    </span>
                  {:else}
                    <span class="inline-flex items-center gap-1 px-2 py-0.5 rounded-md text-xs font-medium bg-[#141b29] text-slate-400 border border-[#212c42]">
                      Manual
                    </span>
                  {/if}
                </td>
                <td class="px-5 py-3.5 whitespace-nowrap">
                  {#if p.status === 'CONFIRMED'}
                    <span class="inline-flex items-center gap-1 text-xs text-emerald-400 font-medium">
                      <CheckCircle2 class="w-3.5 h-3.5" aria-hidden="true" /> Confirmada
                    </span>
                  {:else}
                    <span class="inline-flex items-center gap-1 text-xs text-amber-400 font-medium">
                      <Clock class="w-3.5 h-3.5" aria-hidden="true" /> Rascunho
                    </span>
                  {/if}
                </td>
                <td class="px-5 py-3.5 text-right font-semibold text-white font-mono whitespace-nowrap tabular-nums">
                  {formatBRL(p.total_amount)}
                </td>
                <td class="px-5 py-3.5 text-center whitespace-nowrap">
                  <div class="inline-flex items-center justify-center gap-1.5">
                    <button
                      onclick={() => openDetails(p)}
                      class="p-1.5 rounded-md bg-[#182030] hover:bg-emerald-500/10 text-slate-300 hover:text-emerald-400 transition-colors cursor-pointer focus:outline-none focus-visible:ring-1 focus-visible:ring-emerald-400"
                      title="Ver itens da compra"
                      aria-label="Ver itens da compra de {formatDate(p.purchased_at)}"
                    >
                      <Eye class="w-3.5 h-3.5" aria-hidden="true" />
                    </button>
                    {#if p.status === 'DRAFT'}
                      <button
                        onclick={() => triggerEdit(p)}
                        class="p-1.5 rounded-md bg-[#182030] hover:bg-emerald-500/20 text-emerald-400 border border-emerald-500/30 transition-colors cursor-pointer focus:outline-none focus-visible:ring-1 focus-visible:ring-emerald-400"
                        title="Confirmar rascunho de compra"
                        aria-label="Confirmar rascunho de compra de {formatDate(p.purchased_at)}"
                      >
                        <CheckCircle2 class="w-3.5 h-3.5" aria-hidden="true" />
                      </button>
                    {/if}
                    {#if auth.isAdmin}
                      {#if p.status !== 'DRAFT'}
                        <button
                          onclick={() => triggerEdit(p)}
                          class="p-1.5 rounded-md bg-[#182030] hover:bg-amber-500/15 text-slate-300 hover:text-amber-400 transition-colors cursor-pointer focus:outline-none focus-visible:ring-1 focus-visible:ring-amber-400"
                          title="Editar compra (Apenas Administrador)"
                          aria-label="Editar compra de {formatDate(p.purchased_at)}"
                        >
                          <Edit3 class="w-3.5 h-3.5" aria-hidden="true" />
                        </button>
                      {/if}
                      <button
                        onclick={() => promptDeletePurchase(p)}
                        class="p-1.5 rounded-md bg-[#182030] hover:bg-rose-500/15 text-slate-400 hover:text-rose-400 transition-colors cursor-pointer focus:outline-none focus-visible:ring-1 focus-visible:ring-rose-400"
                        title="Excluir compra permanentemente (Apenas Administrador)"
                        aria-label="Excluir compra de {formatDate(p.purchased_at)}"
                      >
                        <Trash2 class="w-3.5 h-3.5" aria-hidden="true" />
                      </button>
                    {/if}
                  </div>
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
  </div>

  <!-- Paginação: Carregar mais / fim da lista -->
  {#if filteredList.length > 0 && !loading}
    <div class="flex justify-center">
      {#if hasMore}
        <button
          type="button"
          onclick={loadMore}
          aria-disabled={loadingMore}
          aria-controls="purchase-results"
          class="px-4 py-2 rounded-lg border border-[#1b2234] hover:border-emerald-500/40 bg-[#090d16] text-slate-300 hover:text-emerald-400 text-xs font-medium transition-colors cursor-pointer flex items-center gap-2 aria-disabled:opacity-60 aria-disabled:cursor-wait focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-emerald-400"
        >
          {#if loadingMore}
            <Loader2 class="w-3.5 h-3.5 animate-spin" aria-hidden="true" />
            <span>Carregando mais compras…</span>
          {:else}
            <span>Carregar mais compras</span>
          {/if}
        </button>
      {:else}
        <p class="text-[11px] text-slate-500">
          Fim da lista · <span class="tabular-nums font-mono">{filteredList.length}</span> {filteredList.length === 1 ? 'compra' : 'compras'}
        </p>
      {/if}
    </div>
  {/if}
</div>

<!-- Purchase Detail Modal -->
{#if selectedPurchase}
  <div class="fixed inset-0 z-50 bg-black/75 backdrop-blur-xs flex items-center justify-center p-4 overscroll-contain">
    <div
      role="dialog"
      aria-modal="true"
      aria-labelledby="purchase-detail-title"
      class="bg-[#0e131f] border border-[#232d44] rounded-xl w-full max-w-2xl shadow-xl overflow-hidden"
    >
      <div class="px-5 py-4 border-b border-[#1b2234] flex items-center justify-between">
        <div>
          <h3 id="purchase-detail-title" class="text-sm sm:text-base font-semibold text-white flex items-center gap-2">
            <ReceiptText class="w-4 h-4 text-emerald-400" aria-hidden="true" />
            Detalhes da Compra
          </h3>
          <p class="text-xs text-slate-400 mt-0.5">
            {getStoreName(selectedPurchase.store_id)} • {formatDate(selectedPurchase.purchased_at)} • Comprador: {getUserName(selectedPurchase.user_id)}
          </p>
        </div>
        <button
          onclick={() => selectedPurchase = null}
          class="text-slate-400 hover:text-slate-200 p-1.5 rounded-md hover:bg-[#182030] transition-colors cursor-pointer focus:outline-none focus-visible:ring-1 focus-visible:ring-slate-400"
          title="Fechar"
          aria-label="Fechar detalhes da compra"
        >
          <X class="w-4 h-4" aria-hidden="true" />
        </button>
      </div>

      <div class="p-5">
        {#if selectedPurchase.items && selectedPurchase.items.length > 0}
          <div class="border border-[#1b2234] rounded-lg overflow-hidden max-h-80 overflow-y-auto">
            <table class="w-full text-left text-xs text-slate-300">
              <thead class="bg-[#090d16] text-slate-400 font-medium border-b border-[#1b2234]">
                <tr>
                  <th class="px-4 py-2.5">Item</th>
                  <th class="px-4 py-2.5">Embalagem</th>
                  <th class="px-4 py-2.5 text-right">Preço Total</th>
                  <th class="px-4 py-2.5 text-right text-emerald-400">Normalizado</th>
                  {#if auth.isAdmin}
                    <th class="px-4 py-2.5 text-center">Ações</th>
                  {/if}
                </tr>
              </thead>
              <tbody class="divide-y divide-[#182030]">
                {#each selectedPurchase.items as item}
                  <tr class="hover:bg-[#131926]">
                    <td class="px-4 py-2.5 font-medium text-white">{item.raw_description}</td>
                    <td class="px-4 py-2.5 text-slate-400 font-mono">
                      {item.quantity}x {item.package_size} {item.package_unit}
                    </td>
                    <td class="px-4 py-2.5 text-right font-medium tabular-nums">{formatBRL(item.total_price)}</td>
                    <td class="px-4 py-2.5 text-right font-semibold text-emerald-400 font-mono tabular-nums">
                      {item.normalized_price ? `${formatBRL(item.normalized_price)}/${item.package_unit === 'g' ? 'kg' : (item.package_unit === 'ml' ? 'L' : item.package_unit)}` : '-'}
                    </td>
                    {#if auth.isAdmin}
                      <td class="px-4 py-2.5 text-center whitespace-nowrap">
                        {#if item.id}
                          <button
                            onclick={() => promptDeleteItem(selectedPurchase!.id, item)}
                            class="p-1.5 rounded-md bg-[#182030] hover:bg-rose-500/15 text-slate-400 hover:text-rose-400 transition-colors cursor-pointer focus:outline-none focus-visible:ring-1 focus-visible:ring-rose-400"
                            title="Excluir este item da compra (Apenas Administrador)"
                            aria-label="Excluir item {item.raw_description}"
                          >
                            <Trash2 class="w-3.5 h-3.5" aria-hidden="true" />
                          </button>
                        {/if}
                      </td>
                    {/if}
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        {:else}
          <p class="text-xs text-slate-400 text-center py-6">Nenhum item discriminado nesta compra.</p>
        {/if}

        <div class="mt-4 pt-4 border-t border-[#1b2234] flex flex-wrap justify-between items-center gap-3">
          <div class="flex items-center gap-2">
            <span class="text-xs text-slate-400 font-medium">Total da compra:</span>
            <span class="text-lg font-bold text-white font-mono tabular-nums">{formatBRL(selectedPurchase.total_amount)}</span>
          </div>
          <div class="flex items-center gap-2">
            {#if selectedPurchase.status === 'DRAFT'}
              <button
                onclick={() => {
                  if (selectedPurchase) {
                    const p = selectedPurchase;
                    selectedPurchase = null;
                    triggerEdit(p);
                  }
                }}
                class="px-3.5 py-1.5 rounded-lg bg-emerald-500 hover:bg-emerald-400 text-slate-950 text-xs font-bold flex items-center gap-1.5 transition-colors cursor-pointer focus:outline-none focus-visible:ring-1 focus-visible:ring-emerald-400 shadow-md shadow-emerald-500/20"
                title="Revisar morador e confirmar este rascunho de compra"
              >
                <CheckCircle2 class="w-3.5 h-3.5 stroke-[2.5]" aria-hidden="true" />
                <span>Confirmar Compra</span>
              </button>
            {/if}
            {#if auth.isAdmin}
              <button
                onclick={() => {
                  if (selectedPurchase) {
                    promptDeletePurchase(selectedPurchase);
                  }
                }}
                class="px-3 py-1.5 rounded-lg bg-rose-500/15 hover:bg-rose-500/25 border border-rose-500/30 text-rose-300 text-xs font-semibold flex items-center gap-1.5 transition-colors cursor-pointer focus:outline-none focus-visible:ring-1 focus-visible:ring-rose-400"
                title="Excluir compra inteira permanentemente (Administrador)"
              >
                <Trash2 class="w-3.5 h-3.5" aria-hidden="true" />
                <span>Excluir Compra</span>
              </button>
              {#if selectedPurchase.status !== 'DRAFT'}
                <button
                  onclick={() => {
                    if (selectedPurchase) {
                      triggerEdit(selectedPurchase);
                    }
                  }}
                  class="px-3.5 py-1.5 rounded-lg bg-amber-500/15 hover:bg-amber-500/25 border border-amber-500/30 text-amber-300 text-xs font-semibold flex items-center gap-1.5 transition-colors cursor-pointer focus:outline-none focus-visible:ring-1 focus-visible:ring-amber-400"
                  title="Editar compra e corrigir valores dos itens (Administrador)"
                >
                  <Edit3 class="w-3.5 h-3.5" aria-hidden="true" />
                  <span>Editar Compra</span>
                </button>
              {/if}
            {/if}
          </div>
        </div>
      </div>
    </div>
  </div>
{/if}

<!-- Confirmation Modal: Excluir Compra (Apenas Administrador) -->
{#if purchaseToDelete}
  <div class="fixed inset-0 z-60 bg-black/80 backdrop-blur-xs flex items-center justify-center p-4 overscroll-contain">
    <div
      role="alertdialog"
      aria-modal="true"
      aria-labelledby="delete-purchase-dialog-title"
      aria-describedby="delete-purchase-dialog-desc"
      class="bg-[#0e131f] border border-rose-500/30 rounded-xl w-full max-w-md shadow-2xl overflow-hidden p-5 space-y-4"
    >
      <div class="flex items-start gap-3">
        <div class="w-10 h-10 rounded-full bg-rose-500/10 border border-rose-500/20 flex items-center justify-center shrink-0">
          <Trash2 class="w-5 h-5 text-rose-400" aria-hidden="true" />
        </div>
        <div class="space-y-1">
          <h3 id="delete-purchase-dialog-title" class="text-base font-semibold text-white">
            Excluir Compra?
          </h3>
          <p id="delete-purchase-dialog-desc" class="text-xs text-slate-400">
            Esta ação é irreversível e excluirá permanentemente a compra e todos os itens vinculados a ela. Apenas administradores podem realizar esta exclusão.
          </p>
        </div>
      </div>

      <!-- Resumo da Compra a excluir -->
      <div class="p-3 bg-[#090d16] rounded-lg border border-[#1b2234] text-xs space-y-1.5">
        <div class="flex justify-between">
          <span class="text-slate-400">Estabelecimento:</span>
          <span class="text-white font-medium">{getStoreName(purchaseToDelete.store_id)}</span>
        </div>
        <div class="flex justify-between">
          <span class="text-slate-400">Data da compra:</span>
          <span class="text-white font-mono">{formatDate(purchaseToDelete.purchased_at)}</span>
        </div>
        <div class="flex justify-between">
          <span class="text-slate-400">Comprador:</span>
          <span class="text-white">{getUserName(purchaseToDelete.user_id)}</span>
        </div>
        <div class="flex justify-between pt-1.5 border-t border-[#182030]">
          <span class="text-slate-300 font-semibold">Valor Total:</span>
          <span class="text-emerald-400 font-mono font-bold text-sm">{formatBRL(purchaseToDelete.total_amount)}</span>
        </div>
      </div>

      <div class="flex items-center justify-end gap-2.5 pt-2">
        <button
          type="button"
          disabled={isDeletingPurchase}
          onclick={() => purchaseToDelete = null}
          class="px-4 py-2 rounded-lg bg-[#182030] hover:bg-[#202b40] text-slate-300 hover:text-white text-xs font-medium transition-colors cursor-pointer disabled:opacity-50"
        >
          Cancelar
        </button>
        <button
          type="button"
          disabled={isDeletingPurchase}
          onclick={confirmDeletePurchase}
          class="px-4 py-2 rounded-lg bg-rose-600 hover:bg-rose-500 text-white text-xs font-semibold flex items-center gap-1.5 transition-colors cursor-pointer shadow-sm shadow-rose-950 disabled:opacity-50"
        >
          {#if isDeletingPurchase}
            <Loader2 class="w-3.5 h-3.5 animate-spin" aria-hidden="true" />
            <span>Excluindo...</span>
          {:else}
            <Trash2 class="w-3.5 h-3.5" aria-hidden="true" />
            <span>Sim, Excluir Compra</span>
          {/if}
        </button>
      </div>
    </div>
  </div>
{/if}

<!-- Confirmation Modal: Excluir Item (Apenas Administrador) -->
{#if itemToDelete}
  <div class="fixed inset-0 z-60 bg-black/80 backdrop-blur-xs flex items-center justify-center p-4 overscroll-contain">
    <div
      role="alertdialog"
      aria-modal="true"
      aria-labelledby="delete-item-dialog-title"
      aria-describedby="delete-item-dialog-desc"
      class="bg-[#0e131f] border border-rose-500/30 rounded-xl w-full max-w-md shadow-2xl overflow-hidden p-5 space-y-4"
    >
      <div class="flex items-start gap-3">
        <div class="w-10 h-10 rounded-full bg-rose-500/10 border border-rose-500/20 flex items-center justify-center shrink-0">
          <Trash2 class="w-5 h-5 text-rose-400" aria-hidden="true" />
        </div>
        <div class="space-y-1">
          <h3 id="delete-item-dialog-title" class="text-base font-semibold text-white">
            Remover Item da Compra?
          </h3>
          <p id="delete-item-dialog-desc" class="text-xs text-slate-400">
            O item será excluído permanentemente desta compra e o valor total da nota fiscal será recalculado automaticamente.
          </p>
        </div>
      </div>

      <div class="p-3 bg-[#090d16] rounded-lg border border-[#1b2234] text-xs space-y-1.5">
        <div class="flex justify-between">
          <span class="text-slate-400">Descrição do Item:</span>
          <span class="text-white font-medium">{itemToDelete.rawDescription}</span>
        </div>
        <div class="flex justify-between pt-1.5 border-t border-[#182030]">
          <span class="text-slate-300 font-semibold">Valor do Item:</span>
          <span class="text-rose-400 font-mono font-bold text-sm">{formatBRL(itemToDelete.totalPrice)}</span>
        </div>
      </div>

      <div class="flex items-center justify-end gap-2.5 pt-2">
        <button
          type="button"
          disabled={isDeletingItem}
          onclick={() => itemToDelete = null}
          class="px-4 py-2 rounded-lg bg-[#182030] hover:bg-[#202b40] text-slate-300 hover:text-white text-xs font-medium transition-colors cursor-pointer disabled:opacity-50"
        >
          Cancelar
        </button>
        <button
          type="button"
          disabled={isDeletingItem}
          onclick={confirmDeleteItem}
          class="px-4 py-2 rounded-lg bg-rose-600 hover:bg-rose-500 text-white text-xs font-semibold flex items-center gap-1.5 transition-colors cursor-pointer shadow-sm shadow-rose-950 disabled:opacity-50"
        >
          {#if isDeletingItem}
            <Loader2 class="w-3.5 h-3.5 animate-spin" aria-hidden="true" />
            <span>Removendo...</span>
          {:else}
            <Trash2 class="w-3.5 h-3.5" aria-hidden="true" />
            <span>Sim, Remover Item</span>
          {/if}
        </button>
      </div>
    </div>
  </div>
{/if}

