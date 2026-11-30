<script lang="ts">
  import {
    ShoppingCart,
    BarChart3,
    ReceiptText,
    Boxes,
    Users,
    Store as StoreIcon,
    ListChecks,
    ArrowLeft,
    Home,
    Copy,
    Check,
    Search,
    FileQuestion,
    Sparkles,
    CornerDownLeft,
    RotateCcw
  } from '@lucide/svelte';
  import type { TabId } from './Header.svelte';

  interface Props {
    currentPath?: string;
    onnavigate: (tab: TabId) => void;
    onsearchProduct?: (query: string) => void;
  }

  let {
    currentPath = typeof window !== 'undefined' ? window.location.pathname + window.location.search + window.location.hash : '/404',
    onnavigate,
    onsearchProduct
  }: Props = $props();

  // Estado reativo Svelte 5
  let searchQuery = $state('');
  let copied = $state(false);

  // Diretório de seções úteis do sistema Pechincha
  const directorySections: Array<{
    id: TabId;
    title: string;
    description: string;
    badge: string;
    icon: any;
    keywords: string[];
  }> = [
    {
      id: 'dashboard',
      title: 'Comparador de Preços',
      description: 'Pesquise produtos e descubra qual mercado tem o menor preço unitário (R$/kg, R$/L).',
      badge: 'Economia',
      icon: BarChart3,
      keywords: ['dashboard', 'preço', 'comparador', 'produtos', 'unidade', 'mercado', 'barato']
    },
    {
      id: 'purchases',
      title: 'Histórico de Compras',
      description: 'Consulte notas fiscais capturadas via SEFAZ, fotos com IA ou registros manuais.',
      badge: 'Notas Fiscais',
      icon: ReceiptText,
      keywords: ['compras', 'notas', 'cupons', 'sefaz', 'recibos', 'gastos', 'faturas']
    },
    {
      id: 'pantry',
      title: 'Despensa Doméstica',
      description: 'Monitore o estoque da sua casa e receba previsões de quando os itens vão acabar.',
      badge: 'Estoque',
      icon: Boxes,
      keywords: ['despensa', 'estoque', 'alimentos', 'falta', 'validade', 'reabastecimento', 'pantry']
    },
    {
      id: 'shopping-list',
      title: 'Lista de Compras Inteligente',
      description: 'Gere listas automáticas agrupadas por loja para otimizar suas idas ao supermercado.',
      badge: 'Planejamento',
      icon: ListChecks,
      keywords: ['lista', 'mercado', 'comprar', 'itens', 'carrinho', 'planejamento']
    },
    {
      id: 'household',
      title: 'Racha da Casa',
      description: 'Divisão justa de despesas entre moradores e liquidação facilitada com QR Code Pix.',
      badge: 'Rateio',
      icon: Users,
      keywords: ['racha', 'moradores', 'divisão', 'despesas', 'split', 'pix', 'contas', 'família']
    },
    {
      id: 'stores',
      title: 'Mercados & Lojas',
      description: 'Endereços, mapas de localização e consulta de CNPJ dos seus estabelecimentos.',
      badge: 'Lojas',
      icon: StoreIcon,
      keywords: ['lojas', 'mercados', 'supermercados', 'cnpj', 'endereço', 'cep', 'mapa']
    }
  ];

  // Filtro computado em tempo real
  let filteredSections = $derived(
    searchQuery.trim() === ''
      ? directorySections
      : directorySections.filter((sec) => {
          const q = searchQuery.toLowerCase().trim();
          return (
            sec.title.toLowerCase().includes(q) ||
            sec.description.toLowerCase().includes(q) ||
            sec.keywords.some((k) => k.includes(q))
          );
        })
  );

  function handleGoBack() {
    if (typeof window !== 'undefined' && window.history.length > 1) {
      window.history.back();
    } else {
      onnavigate('dashboard');
    }
  }

  async function handleCopyUrl() {
    if (typeof navigator !== 'undefined' && navigator.clipboard) {
      try {
        await navigator.clipboard.writeText(window.location.href);
        copied = true;
        setTimeout(() => {
          copied = false;
        }, 2500);
      } catch (err) {
        console.error('Falha ao copiar URL:', err);
      }
    }
  }

  function handleSearchSubmit(e: SubmitEvent) {
    e.preventDefault();
    const q = searchQuery.trim();
    if (!q) return;

    // Se o usuário digitou algo e há uma seção exata que bate, navega para ela
    if (filteredSections.length === 1) {
      onnavigate(filteredSections[0].id);
      return;
    }

    // Caso contrário, busca o termo como produto no dashboard
    if (onsearchProduct) {
      onsearchProduct(q);
    }
    onnavigate('dashboard');
  }
</script>

<div class="relative w-full max-w-5xl mx-auto py-8 sm:py-12 px-4 sm:px-6">
  <!-- Efeito de iluminação de fundo (Glow sutil) -->
  <div
    class="pointer-events-none absolute top-1/6 left-1/2 -translate-x-1/2 -translate-y-1/2 w-[340px] sm:w-[600px] h-[340px] sm:h-[400px] bg-gradient-to-tr from-emerald-500/10 via-emerald-600/5 to-transparent blur-3xl rounded-full -z-10"
    aria-hidden="true"
  ></div>

  <!-- Header da Página 404 -->
  <div class="text-center space-y-4 max-w-2xl mx-auto">
    <!-- Badge de Status -->
    <div class="inline-flex items-center gap-2 px-3 py-1 rounded-full bg-[#121927] border border-emerald-500/30 text-emerald-400 text-xs font-mono shadow-sm">
      <span class="w-2 h-2 rounded-full bg-emerald-400 animate-pulse" aria-hidden="true"></span>
      <span class="font-semibold tracking-wide">ERRO 404 &bull; PÁGINA NÃO ENCONTRADA</span>
    </div>

    <!-- Título Principal com metáfora de compras da casa -->
    <h1 class="text-3xl sm:text-4xl md:text-5xl font-extrabold text-white tracking-tight leading-tight">
      Ops! Esse corredor <span class="bg-gradient-to-r from-emerald-400 to-teal-300 bg-clip-text text-transparent">está vazio</span>.
    </h1>

    <p class="text-sm sm:text-base text-slate-400 leading-relaxed max-w-xl mx-auto">
      Parece que o item ou a página que você tentou acessar não existe no Pechincha, foi movida para outra prateleira ou a URL foi digitada incorretamente.
    </p>

    <!-- Indicador de URL com botão de copiar -->
    <div class="inline-flex items-center gap-2 max-w-full px-3 py-1.5 rounded-lg bg-[#0e131f] border border-[#1b2234] text-xs text-slate-400">
      <span class="text-slate-500 shrink-0 font-mono">Rota:</span>
      <code class="font-mono text-emerald-300 truncate max-w-[240px] sm:max-w-md select-all" title={currentPath}>
        {currentPath || '/404'}
      </code>
      <button
        onclick={handleCopyUrl}
        class="ml-1 p-1 rounded hover:bg-[#182030] text-slate-400 hover:text-slate-200 transition-colors cursor-pointer shrink-0"
        title="Copiar URL solicitada"
        aria-label="Copiar URL"
      >
        {#if copied}
          <Check class="w-3.5 h-3.5 text-emerald-400" aria-hidden="true" />
        {:else}
          <Copy class="w-3.5 h-3.5" aria-hidden="true" />
        {/if}
      </button>
    </div>
  </div>

  <!-- Ilustração Artística do Cupom Fiscal 404 -->
  <div class="my-8 sm:my-10 flex justify-center">
    <div class="relative w-full max-w-md p-5 rounded-2xl bg-gradient-to-b from-[#111726] to-[#0c101a] border border-[#1f293d] shadow-2xl shadow-emerald-950/20">
      <!-- Topo Serrilhado do Cupom Fiscal -->
      <div class="flex items-center justify-between pb-3 border-b border-dashed border-[#243047] text-xs text-slate-400">
        <div class="flex items-center gap-1.5 text-emerald-400 font-semibold tracking-wide">
          <ShoppingCart class="w-4 h-4" aria-hidden="true" />
          <span>PECHINCHA RESIDENCIAL</span>
        </div>
        <span class="font-mono text-[11px] text-slate-500">CUPOM NÃO FISCAL</span>
      </div>

      <!-- Detalhes Fiscais / Itens -->
      <div class="py-4 space-y-2.5 font-mono text-xs">
        <div class="flex justify-between items-center text-slate-400">
          <span>001 ROTA SOLICITADA</span>
          <span class="text-rose-400 font-bold">NÃO ENCONTRADA</span>
        </div>
        <div class="flex justify-between items-center text-slate-400">
          <span>002 CÓDIGO DO STATUS</span>
          <span class="text-amber-400 font-bold">HTTP 404</span>
        </div>
        <div class="flex justify-between items-center text-slate-400">
          <span>003 ESTOQUE DISPONÍVEL</span>
          <span class="text-slate-500">0 UN</span>
        </div>
        <div class="pt-2 border-t border-[#1b2438] flex justify-between items-center text-white font-semibold">
          <span>TOTAL A PAGAR</span>
          <span class="text-emerald-400 text-sm">R$ 0,00</span>
        </div>
      </div>

      <!-- Código de Barras Decorativo com efeito 404 -->
      <div class="pt-3 border-t border-dashed border-[#243047] flex flex-col items-center">
        <div class="flex items-center gap-1 sm:gap-1.5 h-9 opacity-75 py-1" aria-hidden="true">
          <span class="w-1 h-full bg-slate-400"></span>
          <span class="w-0.5 h-full bg-slate-500"></span>
          <span class="w-1.5 h-full bg-emerald-400"></span>
          <span class="w-0.5 h-full bg-slate-600"></span>
          <span class="w-2 h-full bg-slate-300"></span>
          <span class="w-1 h-full bg-slate-500"></span>
          <span class="w-0.5 h-full bg-emerald-400"></span>
          <span class="w-1.5 h-full bg-slate-400"></span>
          <span class="w-0.5 h-full bg-slate-600"></span>
          <span class="w-2 h-full bg-slate-400"></span>
          <span class="w-1 h-full bg-emerald-400"></span>
          <span class="w-0.5 h-full bg-slate-500"></span>
          <span class="w-1.5 h-full bg-slate-300"></span>
          <span class="w-0.5 h-full bg-slate-600"></span>
          <span class="w-1 h-full bg-slate-400"></span>
          <span class="w-2 h-full bg-emerald-400"></span>
        </div>
        <span class="text-[10px] font-mono text-slate-500 tracking-widest mt-1">
          404-PECHINCHA-RESOURCE-NOT-FOUND
        </span>
      </div>
    </div>
  </div>

  <!-- Ações Principais de Resgate -->
  <div class="flex flex-wrap items-center justify-center gap-3 mb-10">
    <button
      onclick={() => onnavigate('dashboard')}
      class="inline-flex items-center gap-2 px-5 py-2.5 rounded-xl bg-emerald-500 hover:bg-emerald-400 active:scale-98 text-slate-950 font-bold text-sm shadow-lg shadow-emerald-500/20 transition-all cursor-pointer focus:outline-none focus-visible:ring-2 focus-visible:ring-emerald-400"
    >
      <Home class="w-4 h-4 stroke-[2.3]" aria-hidden="true" />
      <span>Ir para o Início (Preços)</span>
    </button>

    <button
      onclick={handleGoBack}
      class="inline-flex items-center gap-2 px-4 py-2.5 rounded-xl bg-[#121826] hover:bg-[#1a2337] active:scale-98 border border-[#232e47] text-slate-200 font-medium text-sm transition-all cursor-pointer focus:outline-none focus-visible:ring-2 focus-visible:ring-emerald-400"
    >
      <ArrowLeft class="w-4 h-4" aria-hidden="true" />
      <span>Voltar à página anterior</span>
    </button>

    <button
      onclick={() => {
        if (typeof window !== 'undefined') window.location.reload();
      }}
      class="inline-flex items-center gap-2 px-3.5 py-2.5 rounded-xl bg-transparent hover:bg-[#141b2b] text-slate-400 hover:text-slate-200 text-sm transition-colors cursor-pointer focus:outline-none"
      title="Tentar recarregar a página"
    >
      <RotateCcw class="w-3.5 h-3.5" aria-hidden="true" />
      <span class="hidden sm:inline">Recarregar</span>
    </button>
  </div>

  <!-- Campo de Busca Rápida Integrada -->
  <div class="max-w-xl mx-auto mb-10">
    <form onsubmit={handleSearchSubmit} class="relative">
      <div class="relative flex items-center">
        <Search class="absolute left-3.5 w-4 h-4 text-slate-400 pointer-events-none" aria-hidden="true" />
        <input
          type="text"
          bind:value={searchQuery}
          placeholder="O que você estava procurando? (ex: arroz, despensa, lista, notas...)"
          class="w-full pl-10 pr-24 py-2.5 rounded-xl bg-[#0c101a] border border-[#1f293d] focus:border-emerald-500 focus:ring-1 focus:ring-emerald-500 text-sm text-slate-100 placeholder-slate-500 transition-colors outline-none"
        />
        <button
          type="submit"
          class="absolute right-1.5 px-3 py-1.5 rounded-lg bg-[#182030] hover:bg-emerald-500 hover:text-slate-950 text-slate-300 text-xs font-semibold transition-all cursor-pointer flex items-center gap-1"
        >
          <span>Ir</span>
          <CornerDownLeft class="w-3 h-3" aria-hidden="true" />
        </button>
      </div>
    </form>
  </div>

  <!-- Diretório Rápido de Seções (Atalhos Sugeridos) -->
  <div class="mt-8 border-t border-[#182030] pt-8">
    <div class="flex items-center justify-between mb-4">
      <div class="flex items-center gap-2 text-xs font-semibold text-slate-400 uppercase tracking-wider">
        <Sparkles class="w-3.5 h-3.5 text-emerald-400" aria-hidden="true" />
        <span>Navegue diretamente pelas seções da residência</span>
      </div>
      {#if searchQuery}
        <span class="text-xs text-slate-500">
          {filteredSections.length} {filteredSections.length === 1 ? 'resultado' : 'resultados'}
        </span>
      {/if}
    </div>

    {#if filteredSections.length === 0}
      <div class="text-center py-8 bg-[#0c101a] rounded-xl border border-[#1b2234]">
        <FileQuestion class="w-8 h-8 text-slate-500 mx-auto mb-2" aria-hidden="true" />
        <p class="text-sm text-slate-300 font-medium">Nenhuma seção correspondente encontrada</p>
        <p class="text-xs text-slate-500 mt-1">Tente pesquisar por termos como "preços", "compras", "moradores" ou clique no botão abaixo.</p>
        <button
          onclick={() => onnavigate('dashboard')}
          class="mt-3 text-xs text-emerald-400 hover:text-emerald-300 font-medium underline cursor-pointer"
        >
          Ir para o painel principal
        </button>
      </div>
    {:else}
      <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-3">
        {#each filteredSections as section (section.id)}
          {@const Icon = section.icon}
          <button
            onclick={() => onnavigate(section.id)}
            class="group text-left p-4 rounded-xl bg-[#0c101a] hover:bg-[#111726] border border-[#1a2336] hover:border-emerald-500/40 transition-all duration-200 hover:-translate-y-0.5 cursor-pointer flex flex-col justify-between"
          >
            <div>
              <div class="flex items-center justify-between mb-2">
                <div class="p-2 rounded-lg bg-[#141c2c] group-hover:bg-emerald-500/10 text-slate-300 group-hover:text-emerald-400 transition-colors">
                  <Icon class="w-4 h-4" aria-hidden="true" />
                </div>
                <span class="text-[10px] font-mono px-2 py-0.5 rounded-full bg-[#162032] text-slate-400 group-hover:text-emerald-300 transition-colors">
                  {section.badge}
                </span>
              </div>
              <h3 class="text-sm font-semibold text-white group-hover:text-emerald-300 transition-colors">
                {section.title}
              </h3>
              <p class="text-xs text-slate-400 mt-1 line-clamp-2 leading-relaxed">
                {section.description}
              </p>
            </div>
            <div class="mt-3 flex items-center gap-1 text-[11px] font-medium text-emerald-400/80 group-hover:text-emerald-300">
              <span>Acessar</span>
              <span class="transition-transform group-hover:translate-x-0.5">&rarr;</span>
            </div>
          </button>
        {/each}
      </div>
    {/if}
  </div>
</div>
