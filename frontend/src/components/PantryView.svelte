<script lang="ts">
  import { onMount } from 'svelte';
  import {
    Boxes,
    Search,
    RefreshCw,
    AlertTriangle,
    CheckCircle2,
    XCircle,
    ShoppingCart,
    Store,
    Calendar,
    Sparkles,
    SlidersHorizontal,
    TrendingDown,
    Plus,
    Tag
  } from '@lucide/svelte';
  import type { PantryItemView, PantryItemStatus } from '../types';
  import { api } from '../lib/api';
  import { formatDateBR } from '../lib/date';
  import { normalizeSearchText } from '../lib/text';

  interface Props {
    onAddToList?: (product: PantryItemView) => void;
  }

  let { onAddToList }: Props = $props();

  let items = $state<PantryItemView[]>([]);
  let loading = $state(true);
  let recalculating = $state(false);
  let errorMessage = $state('');
  let successMessage = $state('');

  // Filtros de busca e status
  let searchQuery = $state('');
  let statusFilter = $state<'ALL' | 'OUT_OF_STOCK' | 'RUNNING_LOW' | 'IN_STOCK'>('ALL');
  let selectedCategory = $state('ALL');

  async function loadPantry() {
    loading = true;
    errorMessage = '';
    try {
      items = await api.getPantryItems();
    } catch (err: any) {
      errorMessage = err.message || 'Falha ao carregar itens da despensa.';
    } finally {
      loading = false;
    }
  }

  onMount(() => {
    loadPantry();
  });

  async function handleRecalculate() {
    recalculating = true;
    errorMessage = '';
    try {
      const res = await api.recalculatePantry();
      successMessage = res.message || 'Previsões da despensa recalculadas com sucesso!';
      await loadPantry();
      setTimeout(() => {
        successMessage = '';
      }, 4000);
    } catch (err: any) {
      errorMessage = err.message || 'Falha ao recalcular despensa.';
    } finally {
      recalculating = false;
    }
  }

  async function handleStatusChange(item: PantryItemView, newStatus: PantryItemStatus) {
    const oldStatus = item.status;
    item.status = newStatus; // Otimista

    const targetId = item.canonical_product_id || item.id;
    try {
      await api.updatePantryStatus(targetId, newStatus);
    } catch (err: any) {
      item.status = oldStatus; // Rollback
      errorMessage = err.message || 'Falha ao atualizar status do produto.';
    }
  }

  async function handleToggleMonitored(item: PantryItemView) {
    const newMonitored = !item.is_monitored;
    item.is_monitored = newMonitored;

    const targetId = item.canonical_product_id || item.id;
    try {
      await api.togglePantryMonitored(targetId, newMonitored);
    } catch (err: any) {
      item.is_monitored = !newMonitored; // Rollback
      errorMessage = err.message || 'Falha ao atualizar monitoramento.';
    }
  }

  // Estatísticas calculadas
  let totalMonitored = $derived(items.filter((it) => it.is_monitored).length);
  let totalOutOfStock = $derived(items.filter((it) => it.is_monitored && it.status === 'OUT_OF_STOCK').length);
  let totalRunningLow = $derived(items.filter((it) => it.is_monitored && it.status === 'RUNNING_LOW').length);
  let totalInStock = $derived(items.filter((it) => it.is_monitored && it.status === 'IN_STOCK').length);

  // Lista de categorias únicas para filtro
  let categories = $derived(['ALL', ...new Set(items.map((it) => it.category || 'Geral'))]);

  // Lista filtrada
  let filteredItems = $derived(
    items.filter((it) => {
      if (statusFilter !== 'ALL' && it.status !== statusFilter) {
        return false;
      }
      if (selectedCategory !== 'ALL' && it.category !== selectedCategory) {
        return false;
      }
      if (searchQuery.trim() !== '') {
        const q = normalizeSearchText(searchQuery.trim());
        return (
          normalizeSearchText(it.product_name).includes(q) ||
          normalizeSearchText(it.category).includes(q) ||
          normalizeSearchText(it.cheapest_store_name).includes(q)
        );
      }
      return true;
    })
  );

  function formatDate(iso?: string) {
    return formatDateBR(iso, { day: '2-digit', month: 'short' }, 'N/A');
  }
</script>

<div class="space-y-6">
  <!-- Header do Módulo -->
  <div class="flex flex-col sm:flex-row items-start sm:items-center justify-between gap-4 bg-white dark:bg-slate-900 p-6 rounded-2xl border border-slate-200 dark:border-slate-800 shadow-xs">
    <div class="flex items-center gap-3">
      <div class="p-3 bg-amber-500/10 text-amber-600 dark:text-amber-400 rounded-xl">
        <Boxes class="w-7 h-7" aria-hidden="true" />
      </div>
      <div>
        <h2 class="text-xl font-bold text-slate-900 dark:text-white flex items-center gap-2">
          Despensa Inteligente
        </h2>
        <p class="text-sm text-slate-500 dark:text-slate-400">
          Previsão de reabastecimento baseada na frequência e volume de consumo real da residência.
        </p>
      </div>
    </div>

    <button
      onclick={handleRecalculate}
      disabled={recalculating}
      class="inline-flex items-center gap-2 px-4 py-2.5 bg-slate-100 hover:bg-slate-200 dark:bg-slate-800 dark:hover:bg-slate-700 text-slate-700 dark:text-slate-200 rounded-xl font-medium text-sm transition-all shadow-xs cursor-pointer disabled:opacity-50"
    >
      <RefreshCw class="w-4 h-4 {recalculating ? 'animate-spin text-indigo-500' : ''}" aria-hidden="true" />
      {recalculating ? 'Recalculando...' : 'Recalcular Previsões'}
    </button>
  </div>

  {#if errorMessage}
    <div class="p-4 bg-red-50 dark:bg-red-900/20 border border-red-200 dark:border-red-800 text-red-600 dark:text-red-400 rounded-xl text-sm flex items-center justify-between">
      <span>{errorMessage}</span>
      <button onclick={() => (errorMessage = '')} class="text-red-500 hover:text-red-700 font-bold ml-2">×</button>
    </div>
  {/if}

  {#if successMessage}
    <div class="p-4 bg-emerald-50 dark:bg-emerald-900/20 border border-emerald-200 dark:border-emerald-800 text-emerald-600 dark:text-emerald-400 rounded-xl text-sm flex items-center justify-between">
      <span>{successMessage}</span>
      <button onclick={() => (successMessage = '')} class="text-emerald-500 hover:text-emerald-700 font-bold ml-2">×</button>
    </div>
  {/if}

  <!-- KPI Summary Cards -->
  <div class="grid grid-cols-2 md:grid-cols-4 gap-4">
    <div class="p-4 bg-white dark:bg-slate-900 rounded-2xl border border-slate-200 dark:border-slate-800 shadow-xs flex items-center gap-3.5">
      <div class="p-2.5 bg-slate-100 dark:bg-slate-800 text-slate-600 dark:text-slate-300 rounded-xl">
        <Boxes class="w-5 h-5" aria-hidden="true" />
      </div>
      <div>
        <p class="text-xs font-medium text-slate-500 dark:text-slate-400 uppercase tracking-wider">Monitorados</p>
        <p class="text-2xl font-bold text-slate-900 dark:text-white">{totalMonitored}</p>
      </div>
    </div>

    <button
      onclick={() => (statusFilter = statusFilter === 'OUT_OF_STOCK' ? 'ALL' : 'OUT_OF_STOCK')}
      class="p-4 bg-white dark:bg-slate-900 rounded-2xl border text-left transition-all cursor-pointer shadow-xs flex items-center gap-3.5 {statusFilter === 'OUT_OF_STOCK' ? 'ring-2 ring-red-500 border-red-500' : 'border-slate-200 dark:border-slate-800 hover:border-red-300 dark:hover:border-red-800'}"
    >
      <div class="p-2.5 bg-red-50 dark:bg-red-900/30 text-red-600 dark:text-red-400 rounded-xl">
        <XCircle class="w-5 h-5" aria-hidden="true" />
      </div>
      <div>
        <p class="text-xs font-medium text-red-600 dark:text-red-400 uppercase tracking-wider">Esgotados</p>
        <p class="text-2xl font-bold text-red-600 dark:text-red-400">{totalOutOfStock}</p>
      </div>
    </button>

    <button
      onclick={() => (statusFilter = statusFilter === 'RUNNING_LOW' ? 'ALL' : 'RUNNING_LOW')}
      class="p-4 bg-white dark:bg-slate-900 rounded-2xl border text-left transition-all cursor-pointer shadow-xs flex items-center gap-3.5 {statusFilter === 'RUNNING_LOW' ? 'ring-2 ring-amber-500 border-amber-500' : 'border-slate-200 dark:border-slate-800 hover:border-amber-300 dark:hover:border-amber-800'}"
    >
      <div class="p-2.5 bg-amber-50 dark:bg-amber-900/30 text-amber-600 dark:text-amber-400 rounded-xl">
        <AlertTriangle class="w-5 h-5" aria-hidden="true" />
      </div>
      <div>
        <p class="text-xs font-medium text-amber-600 dark:text-amber-400 uppercase tracking-wider">Acabando</p>
        <p class="text-2xl font-bold text-amber-600 dark:text-amber-400">{totalRunningLow}</p>
      </div>
    </button>

    <button
      onclick={() => (statusFilter = statusFilter === 'IN_STOCK' ? 'ALL' : 'IN_STOCK')}
      class="p-4 bg-white dark:bg-slate-900 rounded-2xl border text-left transition-all cursor-pointer shadow-xs flex items-center gap-3.5 {statusFilter === 'IN_STOCK' ? 'ring-2 ring-emerald-500 border-emerald-500' : 'border-slate-200 dark:border-slate-800 hover:border-emerald-300 dark:hover:border-emerald-800'}"
    >
      <div class="p-2.5 bg-emerald-50 dark:bg-emerald-900/30 text-emerald-600 dark:text-emerald-400 rounded-xl">
        <CheckCircle2 class="w-5 h-5" aria-hidden="true" />
      </div>
      <div>
        <p class="text-xs font-medium text-emerald-600 dark:text-emerald-400 uppercase tracking-wider">Em Estoque</p>
        <p class="text-2xl font-bold text-emerald-600 dark:text-emerald-400">{totalInStock}</p>
      </div>
    </button>
  </div>

  <!-- Filtros e Barra de Busca -->
  <div class="flex flex-col sm:flex-row items-stretch sm:items-center justify-between gap-3 bg-white dark:bg-slate-900 p-4 rounded-2xl border border-slate-200 dark:border-slate-800 shadow-xs">
    <div class="relative flex-1">
      <Search class="w-4 h-4 text-slate-400 absolute left-3.5 top-1/2 -translate-y-1/2" aria-hidden="true" />
      <input
        type="text"
        bind:value={searchQuery}
        placeholder="Buscar na despensa (ex: Café, Arroz, Detergente)..."
        class="w-full pl-10 pr-4 py-2 bg-slate-50 dark:bg-slate-800 border border-slate-200 dark:border-slate-700 rounded-xl text-sm text-slate-900 dark:text-white focus:outline-hidden focus:ring-2 focus:ring-indigo-500 transition-all"
      />
    </div>

    <!-- Filtro de Categoria -->
    <div class="flex items-center gap-2 overflow-x-auto pb-1 sm:pb-0">
      <select
        bind:value={selectedCategory}
        aria-label="Filtrar por Categoria"
        class="px-3 py-2 bg-slate-50 dark:bg-slate-800 border border-slate-200 dark:border-slate-700 rounded-xl text-sm text-slate-700 dark:text-slate-300 focus:outline-hidden focus:ring-2 focus:ring-indigo-500 cursor-pointer"
      >
        {#each categories as cat}
          <option value={cat}>{cat === 'ALL' ? 'Todas as Categorias' : cat}</option>
        {/each}
      </select>

      <!-- Botão Limpar Filtro de Status se ativo -->
      {#if statusFilter !== 'ALL'}
        <button
          onclick={() => (statusFilter = 'ALL')}
          class="px-3 py-2 text-xs bg-slate-100 hover:bg-slate-200 dark:bg-slate-800 dark:hover:bg-slate-700 text-slate-600 dark:text-slate-300 rounded-xl font-medium cursor-pointer"
        >
          Limpar Filtro ({statusFilter})
        </button>
      {/if}
    </div>
  </div>

  <!-- Lista de Itens da Despensa -->
  {#if loading}
    <div class="py-16 text-center text-slate-400 flex flex-col items-center justify-center gap-3">
      <RefreshCw class="w-8 h-8 animate-spin text-indigo-500" aria-hidden="true" />
      <p class="text-sm">Carregando despensa e calculando previsões...</p>
    </div>
  {:else if filteredItems.length === 0}
    <div class="py-16 bg-white dark:bg-slate-900 rounded-2xl border border-dashed border-slate-200 dark:border-slate-800 text-center flex flex-col items-center justify-center p-6">
      <Boxes class="w-12 h-12 text-slate-300 dark:text-slate-600 mb-3" aria-hidden="true" />
      <h3 class="text-base font-semibold text-slate-800 dark:text-slate-200">Nenhum produto encontrado</h3>
      <p class="text-sm text-slate-500 dark:text-slate-400 mt-1 max-w-sm">
        {searchQuery ? 'Nenhum item corresponde à busca informada.' : 'Cadastre compras no sistema para que o algoritmo de consumo calcule a despensa.'}
      </p>
    </div>
  {:else}
    <div class="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-5">
      {#each filteredItems as item (item.canonical_product_id)}
        <div class="bg-white dark:bg-slate-900 rounded-2xl border border-slate-200 dark:border-slate-800 p-5 shadow-xs hover:border-slate-300 dark:hover:border-slate-700 transition-all flex flex-col justify-between gap-4">
          <!-- Topo do Card: Nome e Categoria -->
          <div>
            <div class="flex items-start justify-between gap-3 mb-2">
              <div>
                <span class="inline-block text-[11px] font-medium tracking-wide uppercase px-2 py-0.5 rounded-md bg-slate-100 dark:bg-slate-800 text-slate-600 dark:text-slate-400 mb-1">
                  {item.category || 'Geral'}
                </span>
                <h3 class="font-bold text-slate-900 dark:text-white text-base leading-snug">
                  {item.product_name}
                </h3>
              </div>

              <!-- Badge de Status -->
              {#if item.status === 'OUT_OF_STOCK'}
                <span class="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full text-xs font-semibold bg-red-100 dark:bg-red-900/30 text-red-700 dark:text-red-400 border border-red-200 dark:border-red-800/40 shrink-0">
                  <span class="w-1.5 h-1.5 rounded-full bg-red-600 animate-pulse"></span>
                  Esgotado
                </span>
              {:else if item.status === 'RUNNING_LOW'}
                <span class="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full text-xs font-semibold bg-amber-100 dark:bg-amber-900/30 text-amber-700 dark:text-amber-400 border border-amber-200 dark:border-amber-800/40 shrink-0">
                  <span class="w-1.5 h-1.5 rounded-full bg-amber-500"></span>
                  Acabando
                </span>
              {:else}
                <span class="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full text-xs font-semibold bg-emerald-100 dark:bg-emerald-900/30 text-emerald-700 dark:text-emerald-400 border border-emerald-200 dark:border-emerald-800/40 shrink-0">
                  <span class="w-1.5 h-1.5 rounded-full bg-emerald-500"></span>
                  Em Estoque
                </span>
              {/if}
            </div>

            <!-- Projeção de Dias e Barra de Autonomia -->
            <div class="mt-3 p-3 bg-slate-50 dark:bg-slate-800/60 rounded-xl space-y-2 border border-slate-100 dark:border-slate-800">
              <div class="flex items-center justify-between text-xs">
                <span class="text-slate-500 dark:text-slate-400 font-medium">Autonomia Estimada:</span>
                {#if item.days_remaining !== undefined && item.days_remaining !== null}
                  {#if item.days_remaining <= 0}
                    <span class="font-bold text-red-600 dark:text-red-400">0 dias (Venceu)</span>
                  {:else if item.days_remaining <= 3}
                    <span class="font-bold text-amber-600 dark:text-amber-400">~{item.days_remaining} {item.days_remaining === 1 ? 'dia' : 'dias'} restantes</span>
                  {:else}
                    <span class="font-bold text-emerald-600 dark:text-emerald-400">~{item.days_remaining} dias restantes</span>
                  {/if}
                {:else if item.avg_cycle_days}
                  <span class="font-medium text-slate-700 dark:text-slate-300">Ciclo ~{Math.round(item.avg_cycle_days)} dias</span>
                {:else}
                  <span class="text-slate-400">Sem histórico suficiente</span>
                {/if}
              </div>

              <!-- Barra de Progresso Visual de Consumo -->
              {#if item.days_remaining !== undefined && item.days_remaining !== null}
                {@const maxDays = Math.max(item.avg_cycle_days || 18, 18)}
                {@const percentRemaining = Math.max(0, Math.min(100, (item.days_remaining / maxDays) * 100))}
                <div class="w-full bg-slate-200 dark:bg-slate-700 h-1.5 rounded-full overflow-hidden">
                  <div
                    class="h-full rounded-full transition-all duration-500 {item.status === 'OUT_OF_STOCK' ? 'bg-red-500' : item.status === 'RUNNING_LOW' ? 'bg-amber-500' : 'bg-emerald-500'}"
                    style="width: {percentRemaining}%"
                  ></div>
                </div>
              {/if}

              <!-- Detalhes de Consumo e Última Compra -->
              <div class="grid grid-cols-2 gap-2 pt-1 text-[11px] text-slate-500 dark:text-slate-400 border-t border-slate-200/60 dark:border-slate-700/60">
                <div class="flex items-center gap-1">
                  <Calendar class="w-3.5 h-3.5 shrink-0" aria-hidden="true" />
                  <span>Última: {formatDate(item.last_purchased_at)}</span>
                </div>
                <div class="flex items-center gap-1 justify-end">
                  {#if item.avg_cycle_days}
                    <span>Ciclo: a cada {Math.round(item.avg_cycle_days)}d</span>
                  {:else}
                    <span>1 compra reg.</span>
                  {/if}
                </div>
              </div>
            </div>

            <!-- Menor Preço de Mercado Recente -->
            {#if item.lowest_price_per_unit > 0 && item.cheapest_store_name}
              <div class="mt-3 flex items-center justify-between text-xs bg-indigo-50/60 dark:bg-indigo-950/20 p-2.5 rounded-xl border border-indigo-100/80 dark:border-indigo-900/40">
                <div class="flex items-center gap-1.5 text-indigo-700 dark:text-indigo-300">
                  <Store class="w-4 h-4 shrink-0" aria-hidden="true" />
                  <span class="font-medium truncate max-w-[130px]" title={item.cheapest_store_name}>{item.cheapest_store_name}</span>
                </div>
                <div class="text-right">
                  <span class="font-bold text-indigo-900 dark:text-indigo-200">
                    R$ {item.lowest_price_per_unit.toFixed(2)}
                  </span>
                  <span class="text-[10px] text-indigo-600 dark:text-indigo-400">/{item.base_unit}</span>
                </div>
              </div>
            {/if}
          </div>

          <!-- Ações do Card: Alternadores de Status e Adicionar à Lista -->
          <div class="pt-3 border-t border-slate-100 dark:border-slate-800 space-y-2.5">
            <div class="flex items-center justify-between">
              <span class="text-xs text-slate-500 dark:text-slate-400 font-medium">Alterar Status:</span>
              <div class="flex items-center gap-1 bg-slate-100 dark:bg-slate-800 p-0.5 rounded-lg">
                <button
                  onclick={() => handleStatusChange(item, 'IN_STOCK')}
                  title="Marcar Em Estoque"
                  class="px-2 py-1 text-[11px] font-semibold rounded-md transition-all cursor-pointer {item.status === 'IN_STOCK' ? 'bg-emerald-600 text-white shadow-xs' : 'text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-white'}"
                >
                  <span aria-hidden="true">🟢</span> Estoque
                </button>
                <button
                  onclick={() => handleStatusChange(item, 'RUNNING_LOW')}
                  title="Marcar Acabando"
                  class="px-2 py-1 text-[11px] font-semibold rounded-md transition-all cursor-pointer {item.status === 'RUNNING_LOW' ? 'bg-amber-500 text-white shadow-xs' : 'text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-white'}"
                >
                  <span aria-hidden="true">🟡</span> Acabando
                </button>
                <button
                  onclick={() => handleStatusChange(item, 'OUT_OF_STOCK')}
                  title="Marcar Esgotado"
                  class="px-2 py-1 text-[11px] font-semibold rounded-md transition-all cursor-pointer {item.status === 'OUT_OF_STOCK' ? 'bg-red-600 text-white shadow-xs' : 'text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-white'}"
                >
                  <span aria-hidden="true">🔴</span> Esgotado
                </button>
              </div>
            </div>

            <!-- Botão Adicionar à Lista de Compras -->
            <button
              onclick={() => onAddToList && onAddToList(item)}
              class="w-full py-2 px-3 bg-indigo-50 hover:bg-indigo-100 dark:bg-indigo-900/30 dark:hover:bg-indigo-900/50 text-indigo-700 dark:text-indigo-300 rounded-xl text-xs font-semibold flex items-center justify-center gap-1.5 transition-all cursor-pointer"
            >
              <ShoppingCart class="w-3.5 h-3.5" aria-hidden="true" />
              Adicionar à Lista de Compras
            </button>
          </div>
        </div>
      {/each}
    </div>
  {/if}
</div>
