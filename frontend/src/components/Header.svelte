<script lang="ts">
  import type { Component } from 'svelte';
  import {
    ShoppingCart,
    BarChart3,
    ReceiptText,
    Boxes,
    Users,
    Store as StoreIcon,
    Plus,
    RotateCcw,
    LogOut,
    Shield,
    User as UserIcon,
    ListChecks
  } from '@lucide/svelte';
  import { auth } from '../lib/auth.svelte';

  export type TabId = 'dashboard' | 'purchases' | 'pantry' | 'shopping-list' | 'household' | 'stores';

  interface Props {
    activeTab: TabId | '404';
    pantryAlertCount?: number;
    onselectTab: (tab: TabId) => void;
    onopenPurchaseModal: () => void;
    onresetDatabase: () => void;
  }

  interface NavTabItem {
    id: TabId;
    label: string;
    suffix?: string;
    mobileLabel: string;
    title: string;
    icon: Component<any>;
    hasBadge?: boolean;
  }

  let { activeTab, pantryAlertCount = 0, onselectTab, onopenPurchaseModal, onresetDatabase }: Props = $props();

  const navTabs: NavTabItem[] = [
    { id: 'dashboard', label: 'Preços', mobileLabel: 'Preços', title: 'Comparador de Preços', icon: BarChart3 },
    { id: 'purchases', label: 'Compras', mobileLabel: 'Compras', title: 'Histórico de Compras e Notas Fiscais', icon: ReceiptText },
    { id: 'pantry', label: 'Despensa', mobileLabel: 'Despensa', title: 'Controle de Estoque e Despensa', icon: Boxes, hasBadge: true },
    { id: 'shopping-list', label: 'Lista', suffix: 'de Compras', mobileLabel: 'Lista', title: 'Lista de Compras Inteligente', icon: ListChecks },
    { id: 'household', label: 'Racha', suffix: 'da Casa', mobileLabel: 'Racha', title: 'Racha da Casa - Divisão de Despesas', icon: Users },
    { id: 'stores', label: 'Lojas', mobileLabel: 'Lojas', title: 'Estabelecimentos e Mercados', icon: StoreIcon }
  ];
</script>

<header class="border-b border-[#1b2234] bg-[#0c101a]/90 backdrop-blur-md sticky top-0 z-40 transition-colors">
  <div class="max-w-[1440px] w-full mx-auto px-4 sm:px-6 lg:px-8">
    <div class="h-16 flex items-center justify-between gap-3 lg:gap-6">
      <!-- Left: Brand -->
      <div class="flex items-center gap-2.5 sm:gap-3 shrink-0 select-none">
        <div class="h-9 w-9 rounded-lg bg-emerald-500/10 border border-emerald-500/20 flex items-center justify-center text-emerald-400 shrink-0 shadow-sm shadow-emerald-500/5">
          <ShoppingCart class="w-4 h-4 stroke-[2.2] shrink-0" aria-hidden="true" />
        </div>
        <div class="flex flex-col">
          <div class="font-semibold text-sm sm:text-base text-white tracking-tight leading-none flex items-center gap-1.5">
            <span>Pechincha</span>
            <span class="text-[10px] font-medium bg-emerald-500/15 text-emerald-400 border border-emerald-500/30 px-1.5 py-0.5 rounded-full uppercase tracking-wider leading-none">app</span>
          </div>
          <span class="text-[11px] text-slate-400 leading-none mt-1">Compras & Economia Real</span>
        </div>
      </div>

      <!-- Center: Navigation Tabs (Desktop md+) -->
      <nav class="hidden md:flex items-center justify-center shrink-0" aria-label="Navegação principal">
        <div role="tablist" class="flex items-center bg-[#090d16] border border-[#1b2234] p-1 rounded-xl shadow-inner gap-0.5 lg:gap-1">
          {#each navTabs as tab (tab.id)}
            {@const isActive = activeTab === tab.id}
            {@const Icon = tab.icon}
            <button
              role="tab"
              aria-selected={isActive}
              onclick={() => onselectTab(tab.id)}
              title={tab.title}
              class="inline-flex items-center gap-1.5 lg:gap-2 px-2.5 lg:px-3 py-1.5 rounded-lg text-xs font-medium whitespace-nowrap shrink-0 transition-all cursor-pointer focus:outline-none focus-visible:ring-2 focus-visible:ring-emerald-400/50 select-none {isActive ? 'bg-[#182030] text-emerald-400 shadow-sm border border-[#26334d] font-semibold' : 'text-slate-400 hover:text-slate-200 hover:bg-[#121824]'}"
            >
              <Icon class="w-3.5 h-3.5 shrink-0" aria-hidden="true" />
              <span>{tab.label}</span>{#if tab.suffix}<span class="hidden 2xl:inline ml-1">{tab.suffix}</span>{/if}
              {#if tab.hasBadge && pantryAlertCount > 0}
                <span class="ml-0.5 px-1.5 py-0.5 rounded-full text-[10px] font-bold bg-amber-500/20 text-amber-300 border border-amber-500/30 leading-none shrink-0">
                  {pantryAlertCount}
                </span>
              {/if}
            </button>
          {/each}
        </div>
      </nav>

      <!-- Right: User Info & Actions -->
      <div class="flex items-center gap-2 sm:gap-2.5 shrink-0">
        {#if auth.currentUser}
          <!-- User Profile Badge -->
          <div class="flex items-center gap-2 px-2 sm:px-2.5 py-1.5 rounded-lg bg-[#0e131f] border border-[#1b2234] min-w-0 shrink-0">
            <div class="w-6 h-6 rounded-md {auth.isAdmin ? 'bg-amber-500/10 text-amber-400 border border-amber-500/20' : 'bg-[#1b2234] text-slate-300'} flex items-center justify-center text-xs shrink-0">
              {#if auth.isAdmin}
                <Shield class="w-3.5 h-3.5 shrink-0" aria-hidden="true" />
              {:else}
                <UserIcon class="w-3.5 h-3.5 shrink-0" aria-hidden="true" />
              {/if}
            </div>
            <div class="text-left hidden sm:block min-w-0">
              <div class="text-xs font-medium text-slate-200 leading-none max-w-[90px] lg:max-w-[120px] xl:max-w-[140px] truncate" title={auth.currentUser.name}>
                {auth.currentUser.name}
              </div>
              <div class="text-[10px] {auth.isAdmin ? 'text-amber-400' : 'text-slate-500'} font-medium leading-none mt-1">
                {auth.isAdmin ? 'Administrador' : 'Morador'}
              </div>
            </div>
          </div>
        {/if}

        {#if auth.isAdmin}
          <button
            onclick={onresetDatabase}
            class="hidden lg:inline-flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg border border-[#1b2234] hover:border-rose-500/40 bg-[#0e131f] hover:bg-rose-500/10 text-slate-400 hover:text-rose-300 text-xs font-medium transition-colors cursor-pointer focus:outline-none focus-visible:ring-2 focus-visible:ring-rose-400 whitespace-nowrap shrink-0"
            title="Reiniciar banco de dados (exclusivo para administradores)"
            aria-label="Reiniciar banco de dados"
          >
            <RotateCcw class="w-3.5 h-3.5 shrink-0" aria-hidden="true" />
            <span class="hidden 2xl:inline">Zerar Dados</span>
          </button>
        {/if}

        <button
          onclick={() => onopenPurchaseModal()}
          class="inline-flex items-center gap-1.5 px-3 py-1.5 sm:py-2 rounded-lg bg-emerald-500 hover:bg-emerald-400 active:translate-y-px text-slate-950 font-semibold text-xs whitespace-nowrap shrink-0 transition-all cursor-pointer shadow-sm shadow-emerald-500/10 focus:outline-none focus-visible:ring-2 focus-visible:ring-emerald-400"
        >
          <Plus class="w-3.5 h-3.5 stroke-[2.5] shrink-0" aria-hidden="true" />
          <span>Nova Compra</span>
        </button>

        <!-- Logout Button -->
        <button
          onclick={() => auth.logout()}
          class="p-2 rounded-lg border border-[#1b2234] bg-[#0e131f] hover:bg-rose-500/10 text-slate-400 hover:text-rose-400 hover:border-rose-500/30 transition-colors cursor-pointer focus:outline-none focus-visible:ring-2 focus-visible:ring-rose-400 shrink-0"
          title="Encerrar sessão"
          aria-label="Encerrar sessão"
        >
          <LogOut class="w-3.5 h-3.5 shrink-0" aria-hidden="true" />
        </button>
      </div>
    </div>

    <!-- Mobile Navigation Bar (< md) -->
    <div class="md:hidden pb-3 pt-1">
      <nav aria-label="Navegação móvel">
        <div role="tablist" class="grid grid-cols-6 gap-1 p-1 bg-[#090d16] border border-[#1b2234] rounded-xl">
          {#each navTabs as tab (tab.id)}
            {@const isActive = activeTab === tab.id}
            {@const Icon = tab.icon}
            <button
              role="tab"
              aria-selected={isActive}
              onclick={() => onselectTab(tab.id)}
              class="relative flex flex-col items-center justify-center py-1.5 px-1 rounded-lg text-[10px] font-medium transition-all cursor-pointer focus:outline-none focus-visible:ring-1 focus-visible:ring-emerald-400 select-none {isActive ? 'bg-[#182030] text-emerald-400 border border-[#26334d]' : 'text-slate-400 hover:text-slate-200'}"
            >
              <div class="relative">
                <Icon class="w-3.5 h-3.5 mb-1 shrink-0" aria-hidden="true" />
                {#if tab.hasBadge && pantryAlertCount > 0}
                  <span class="absolute -top-1 -right-1.5 w-2 h-2 rounded-full bg-amber-400 ring-2 ring-[#090d16]" aria-hidden="true"></span>
                {/if}
              </div>
              <span class="truncate max-w-full text-center leading-tight">{tab.mobileLabel}</span>
            </button>
          {/each}
        </div>
      </nav>
    </div>
  </div>
</header>
