<script lang="ts">
  import type { Store, CNPJDetails, CEPDetails } from '../types';
  import {
    Store as StoreIcon,
    Plus,
    Building2,
    Pencil,
    Trash2,
    CheckCircle,
    AlertCircle,
    X,
    Check,
    MapPin,
    Map,
    Search,
    ExternalLink
  } from '@lucide/svelte';
  import { api } from '../lib/api';
  import { auth } from '../lib/auth.svelte';
  import { cleanCNPJ, formatCNPJ, maskCNPJInput, validateCNPJ, searchCNPJ } from '../lib/cnpj';
  import { cleanCEP, formatCEP, maskCEPInput, validateCEP, searchCEP } from '../lib/cep';
  import LocationPickerModal from './LocationPickerModal.svelte';

  interface Props {
    stores: Store[];
    loading: boolean;
    onrefresh: () => void;
  }

  let { stores, loading, onrefresh }: Props = $props();

  const storeList = $derived(stores ?? []);

  let editingStore = $state<Store | null>(null);
  let name = $state('');
  let cnpj = $state('');
  let isSearchingCnpj = $state(false);
  let cnpjFeedback = $state('');
  let cnpjValidationWarning = $state('');
  let cnpjDetails = $state<CNPJDetails | null>(null);
  let cnpjAbortController: AbortController | null = null;
  let cepAbortController: AbortController | null = null;

  let address = $state('');
  let cep = $state('');
  let streetNumber = $state('');
  let isSearchingCep = $state(false);
  let cepFeedback = $state('');
  let isSubmitting = $state(false);
  let feedbackMessage = $state('');
  let errorMessage = $state('');

  // Cached components from CEP lookup to allow dynamic number updates
  let baseStreet = $state('');
  let baseNeighborhood = $state('');
  let baseCityState = $state('');
  let baseCep = $state('');

  // Map modal state
  let isMapModalOpen = $state(false);

  function startEdit(store: Store) {
    editingStore = store;
    name = store.name;
    cnpj = store.cnpj ? maskCNPJInput(store.cnpj) : '';
    cnpjFeedback = '';
    cnpjValidationWarning = '';
    cnpjDetails = null;
    if (cnpjAbortController) {
      cnpjAbortController.abort();
      cnpjAbortController = null;
    }
    if (cepAbortController) {
      cepAbortController.abort();
      cepAbortController = null;
    }
    address = store.address || '';
    cep = '';
    streetNumber = '';
    cepFeedback = '';
    baseStreet = '';
    baseNeighborhood = '';
    baseCityState = '';
    baseCep = '';
    errorMessage = '';
    feedbackMessage = '';
  }

  function cancelEdit() {
    editingStore = null;
    name = '';
    cnpj = '';
    cnpjFeedback = '';
    cnpjValidationWarning = '';
    cnpjDetails = null;
    if (cnpjAbortController) {
      cnpjAbortController.abort();
      cnpjAbortController = null;
    }
    if (cepAbortController) {
      cepAbortController.abort();
      cepAbortController = null;
    }
    isSearchingCnpj = false;
    isSearchingCep = false;
    address = '';
    cep = '';
    streetNumber = '';
    cepFeedback = '';
    baseStreet = '';
    baseNeighborhood = '';
    baseCityState = '';
    baseCep = '';
    errorMessage = '';
  }

  function rebuildAddress() {
    if (!baseStreet && !baseCityState) return;
    let parts: string[] = [];
    if (baseStreet) {
      parts.push(streetNumber.trim() ? `${baseStreet}, ${streetNumber.trim()}` : baseStreet);
    }
    if (baseNeighborhood) parts.push(baseNeighborhood);
    if (baseCityState) parts.push(baseCityState);
    if (baseCep) parts.push(`CEP ${baseCep}`);
    address = parts.join(', ');
  }

  function handleNumberInput() {
    if (baseStreet || baseCityState) {
      rebuildAddress();
    }
  }

  // Tratamento da digitação de CNPJ com máscara e consulta automática (OpenCNPJ)
  function handleCnpjInput(e: Event) {
    const input = e.target as HTMLInputElement;
    const masked = maskCNPJInput(input.value);
    cnpj = masked;

    const clean = cleanCNPJ(masked);
    cnpjFeedback = '';

    if (clean.length === 14) {
      if (!validateCNPJ(clean)) {
        cnpjValidationWarning = 'Dígitos verificadores do CNPJ inválidos (módulo 11).';
        cnpjDetails = null;
        return;
      }
      cnpjValidationWarning = '';
      performCnpjLookup(clean, false);
    } else {
      cnpjValidationWarning = '';
      cnpjDetails = null;
      if (cnpjAbortController) {
        cnpjAbortController.abort();
        cnpjAbortController = null;
      }
      isSearchingCnpj = false;
    }
  }

  async function performCnpjLookup(clean: string, isManualAction = false) {
    if (clean.length !== 14 || !validateCNPJ(clean)) {
      cnpjValidationWarning = 'Informe um CNPJ válido com 14 dígitos numéricos.';
      return;
    }

    if (cnpjAbortController) {
      cnpjAbortController.abort();
    }
    cnpjAbortController = new AbortController();

    isSearchingCnpj = true;
    cnpjValidationWarning = '';
    cnpjFeedback = 'Consultando CNPJ no OpenCNPJ…';

    try {
      const data = await searchCNPJ(clean, cnpjAbortController.signal);
      cnpjDetails = data;
      cnpjFeedback = '';

      const detectedName = data.nome_fantasia || data.razao_social;
      if (!name.trim() || name.trim() === 'Novo Estabelecimento') {
        name = detectedName;
      }

      if (data.formatted_address) {
        address = data.formatted_address;
      }

      if (data.tipo_logradouro || data.logradouro) {
        baseStreet = [data.tipo_logradouro, data.logradouro].filter(Boolean).join(' ');
      }
      if (data.numero && data.numero.toUpperCase() !== 'S/N' && data.numero.toUpperCase() !== 'SN') {
        streetNumber = data.numero;
      }
      if (data.bairro) {
        baseNeighborhood = data.bairro;
      }
      if (data.municipio || data.uf) {
        baseCityState = data.municipio && data.uf ? `${data.municipio} - ${data.uf}` : (data.municipio || data.uf || '');
      }
      if (data.formatted_cep || data.cep) {
        baseCep = data.formatted_cep || data.cep || '';
        cep = data.formatted_cep || data.cep || '';
      }

      feedbackMessage = `Dados da empresa "${detectedName}" preenchidos automaticamente via OpenCNPJ!`;
    } catch (err: any) {
      if (cnpjAbortController?.signal.aborted) return;
      cnpjDetails = null;
      const msg = err.message || 'Falha ao consultar CNPJ.';
      cnpjFeedback = '';
      if (isManualAction) {
        errorMessage = msg;
      } else {
        cnpjValidationWarning = msg;
      }
    } finally {
      isSearchingCnpj = false;
    }
  }

  function handleManualCnpjSearch() {
    const clean = cleanCNPJ(cnpj);
    performCnpjLookup(clean, true);
  }

  // Tratamento da digitação de CEP com máscara e consulta automática (ViaCEP com fallback)
  function handleCepInput(e: Event) {
    const input = e.target as HTMLInputElement;
    const masked = maskCEPInput(input.value);
    cep = masked;

    const clean = cleanCEP(masked);
    cepFeedback = '';

    if (clean.length === 8) {
      performCepLookup(clean, false);
    } else {
      if (cepAbortController) {
        cepAbortController.abort();
        cepAbortController = null;
      }
      isSearchingCep = false;
    }
  }

  async function performCepLookup(clean: string, isManualAction = false) {
    if (clean.length !== 8) {
      if (isManualAction) {
        errorMessage = 'Informe um CEP válido com 8 dígitos numéricos.';
      }
      return;
    }

    if (cepAbortController) {
      cepAbortController.abort();
    }
    cepAbortController = new AbortController();

    isSearchingCep = true;
    errorMessage = '';
    cepFeedback = 'Consultando CEP…';

    try {
      const data = await searchCEP(clean, cepAbortController.signal);
      baseStreet = data.logradouro || '';
      baseNeighborhood = data.bairro || '';
      baseCityState = data.localidade && data.uf ? `${data.localidade} - ${data.uf}` : (data.localidade || '');
      baseCep = data.formatted_cep || clean;

      rebuildAddress();
      cepFeedback = `Endereço localizado: ${baseStreet ? baseStreet + ', ' : ''}${baseNeighborhood} (${baseCityState})`;
    } catch (err: any) {
      if (cepAbortController?.signal.aborted) return;
      cepFeedback = '';
      errorMessage = err.message || 'Falha ao buscar CEP.';
    } finally {
      isSearchingCep = false;
    }
  }

  function handleManualCepSearch() {
    const clean = cleanCEP(cep);
    performCepLookup(clean, true);
  }

  function handleMapSelect(selectedAddr: string) {
    address = selectedAddr;
    baseStreet = '';
    baseNeighborhood = '';
    baseCityState = '';
    baseCep = '';
    isMapModalOpen = false;
    feedbackMessage = 'Endereço capturado a partir do mapa com sucesso!';
  }

  function openGoogleMapsSearch(query: string) {
    if (!query.trim()) return;
    window.open(`https://www.google.com/maps/search/?api=1&query=${encodeURIComponent(query)}`, '_blank');
  }

  async function handleSubmit(e: Event) {
    e.preventDefault();
    if (!name.trim()) {
      errorMessage = 'Informe o nome do estabelecimento.';
      return;
    }
    isSubmitting = true;
    errorMessage = '';
    feedbackMessage = '';

    try {
      if (editingStore) {
        await api.updateStore(editingStore.id, {
          name: name.trim(),
          cnpj: cnpj.trim(),
          address: address.trim(),
        });
        feedbackMessage = `Estabelecimento "${name.trim()}" atualizado com sucesso!`;
        cancelEdit();
      } else {
        await api.createStore(name.trim(), cnpj.trim(), address.trim());
        name = '';
        cnpj = '';
        cnpjFeedback = '';
        cnpjValidationWarning = '';
        cnpjDetails = null;
        address = '';
        cep = '';
        streetNumber = '';
        cepFeedback = '';
        baseStreet = '';
        baseNeighborhood = '';
        baseCityState = '';
        baseCep = '';
        feedbackMessage = 'Estabelecimento cadastrado com sucesso!';
      }
      onrefresh();
    } catch (err: any) {
      errorMessage = err.message || 'Falha ao salvar estabelecimento.';
    } finally {
      isSubmitting = false;
    }
  }

  async function handleDeleteStore(store: Store) {
    if (!confirm(`Deseja remover o estabelecimento "${store.name}"?`)) return;

    try {
      const res = await api.deleteStore(store.id);
      feedbackMessage = res.message || 'Estabelecimento removido com sucesso.';
      if (editingStore?.id === store.id) {
        cancelEdit();
      }
      onrefresh();
    } catch (err: any) {
      errorMessage = err.message || 'Falha ao remover estabelecimento.';
    }
  }
</script>

<div class="space-y-6">
  <div class="bg-[#0e131f] border border-[#1b2234] p-5 rounded-xl shadow-xs">
    <div class="flex items-center gap-3">
      <div class="h-9 w-9 rounded-lg bg-emerald-500/10 border border-emerald-500/20 text-emerald-400 flex items-center justify-center shrink-0">
        <StoreIcon class="w-4 h-4" aria-hidden="true" />
      </div>
      <div>
        <h2 class="text-base sm:text-lg font-semibold text-white">Estabelecimentos Comerciais</h2>
        <p class="text-xs text-slate-400 mt-0.5">
          Supermercados, feiras e comércios locais monitorados
        </p>
      </div>
    </div>
  </div>

  {#if feedbackMessage}
    <div class="p-3 rounded-lg bg-emerald-500/10 border border-emerald-500/25 text-emerald-300 text-xs flex items-center gap-2" aria-live="polite">
      <CheckCircle class="w-4 h-4 shrink-0" aria-hidden="true" />
      <span>{feedbackMessage}</span>
    </div>
  {/if}
  {#if errorMessage}
    <div class="p-3 rounded-lg bg-rose-500/10 border border-rose-500/25 text-rose-300 text-xs flex items-center gap-2" aria-live="polite">
      <AlertCircle class="w-4 h-4 shrink-0" aria-hidden="true" />
      <span>{errorMessage}</span>
    </div>
  {/if}

  <div class="grid grid-cols-1 lg:grid-cols-3 gap-6">
    <!-- Form to add/edit store -->
    <div class="bg-[#0e131f] border border-[#1b2234] p-5 rounded-xl h-fit shadow-xs">
      <div class="flex items-center justify-between mb-4">
        <h3 class="text-xs sm:text-sm font-semibold text-white flex items-center gap-2">
          {#if editingStore}
            <Pencil class="w-4 h-4 text-amber-400" aria-hidden="true" />
            <span>Editar Estabelecimento</span>
          {:else}
            <Plus class="w-4 h-4 text-emerald-400" aria-hidden="true" />
            <span>Novo Estabelecimento</span>
          {/if}
        </h3>
        {#if editingStore}
          <button
            onclick={cancelEdit}
            class="text-xs text-slate-400 hover:text-slate-200 flex items-center gap-1 cursor-pointer focus:outline-none rounded px-1"
            aria-label="Cancelar edição"
          >
            <X class="w-3.5 h-3.5" aria-hidden="true" /> <span>Cancelar</span>
          </button>
        {/if}
      </div>

      <form onsubmit={handleSubmit} class="space-y-4">
        <div>
          <label for="store-name" class="block text-xs font-medium text-slate-300 mb-1.5">Nome Fantasia *</label>
          <input
            id="store-name"
            name="store-name"
            type="text"
            autocomplete="organization"
            bind:value={name}
            placeholder="Ex: Pão de Açúcar / Assaí / Feira"
            class="w-full px-3 py-2 bg-[#090d16] border border-[#1b2234] focus:border-emerald-500/60 rounded-lg text-slate-100 text-xs focus:outline-none transition-colors"
          />
        </div>

        <div class="space-y-1.5">
          <div class="flex items-center justify-between">
            <label for="store-cnpj" class="block text-xs font-medium text-slate-300">CNPJ (opcional)</label>
            <span class="text-[10px] text-emerald-400/80 font-normal flex items-center gap-1">
              <span class="inline-block w-1.5 h-1.5 rounded-full bg-emerald-400"></span>
              Busca automática OpenCNPJ
            </span>
          </div>

          <div class="relative flex items-center">
            <input
              id="store-cnpj"
              name="store-cnpj"
              type="text"
              inputmode="numeric"
              maxlength="18"
              autocomplete="off"
              value={cnpj}
              oninput={handleCnpjInput}
              onkeydown={(e) => {
                if (e.key === 'Enter') {
                  e.preventDefault();
                  handleManualCnpjSearch();
                }
              }}
              placeholder="00.000.000/0000-00"
              class="w-full pl-3 pr-20 py-2 bg-[#090d16] border rounded-lg text-slate-100 text-xs focus:outline-none transition-colors font-mono {cnpjValidationWarning ? 'border-rose-500/60 focus:border-rose-500' : isSearchingCnpj ? 'border-emerald-500/60' : 'border-[#1b2234] focus:border-emerald-500/60'}"
            />

            <div class="absolute right-1 flex items-center gap-1">
              {#if isSearchingCnpj}
                <div class="flex items-center gap-1 px-2 py-1 text-[11px] text-emerald-400 font-medium animate-pulse">
                  <div class="w-3 h-3 border-2 border-emerald-400 border-t-transparent rounded-full animate-spin" aria-hidden="true"></div>
                  <span class="sr-only sm:not-sr-only">Buscando…</span>
                </div>
              {:else}
                <button
                  type="button"
                  onclick={handleManualCnpjSearch}
                  disabled={cleanCNPJ(cnpj).length !== 14 || isSearchingCnpj}
                  class="px-2 py-1 rounded bg-[#161d2f] hover:bg-emerald-500/20 text-slate-300 hover:text-emerald-300 disabled:opacity-40 disabled:hover:bg-[#161d2f] disabled:hover:text-slate-300 text-[11px] font-medium transition-colors flex items-center gap-1 cursor-pointer focus:outline-none"
                  title="Consultar CNPJ na base pública OpenCNPJ"
                >
                  <Search class="w-3 h-3" aria-hidden="true" />
                  <span>Buscar</span>
                </button>
              {/if}
            </div>
          </div>

          {#if cnpjFeedback}
            <p class="text-[11px] text-emerald-400/90 flex items-center gap-1" aria-live="polite">
              <span class="w-1.5 h-1.5 rounded-full bg-emerald-400 animate-ping"></span>
              <span>{cnpjFeedback}</span>
            </p>
          {/if}

          {#if cnpjValidationWarning}
            <p class="text-[11px] text-rose-400 flex items-center gap-1 animate-in fade-in" aria-live="polite">
              <AlertCircle class="w-3.5 h-3.5 shrink-0" aria-hidden="true" />
              <span>{cnpjValidationWarning}</span>
            </p>
          {/if}

          <!-- Card de Dados da Empresa retornados pela consulta OpenCNPJ -->
          {#if cnpjDetails}
            <div class="p-3 rounded-lg bg-emerald-950/20 border border-emerald-500/30 text-xs space-y-2 animate-in fade-in">
              <div class="flex items-start justify-between gap-2">
                <div class="min-w-0">
                  <div class="flex items-center gap-1.5 text-emerald-400 font-bold truncate">
                    <CheckCircle class="w-4 h-4 shrink-0 text-emerald-400" aria-hidden="true" />
                    <span class="truncate">{cnpjDetails.nome_fantasia || cnpjDetails.razao_social}</span>
                  </div>
                  {#if cnpjDetails.nome_fantasia && cnpjDetails.razao_social && cnpjDetails.nome_fantasia !== cnpjDetails.razao_social}
                    <div class="text-[10px] text-slate-400 truncate pl-5">
                      Razão Social: <span class="text-slate-300">{cnpjDetails.razao_social}</span>
                    </div>
                  {/if}
                </div>
                {#if cnpjDetails.situacao_cadastral}
                  <span class="px-2 py-0.5 rounded text-[10px] font-medium shrink-0 {cnpjDetails.situacao_cadastral.toLowerCase() === 'ativa' ? 'bg-emerald-500/20 text-emerald-300 border border-emerald-500/30' : 'bg-amber-500/20 text-amber-300 border border-amber-500/30'}">
                    {cnpjDetails.situacao_cadastral}
                  </span>
                {/if}
              </div>

              {#if cnpjDetails.formatted_address}
                <div class="text-[11px] text-slate-300 pl-5 flex items-center gap-1.5">
                  <MapPin class="w-3.5 h-3.5 text-slate-400 shrink-0" aria-hidden="true" />
                  <span class="truncate">{cnpjDetails.formatted_address}</span>
                </div>
              {/if}

              {#if cnpjDetails.telefone || cnpjDetails.email}
                <div class="text-[10px] text-slate-400 pl-5 flex flex-wrap gap-x-3 gap-y-1">
                  {#if cnpjDetails.telefone}
                    <span>Tel: <strong class="text-slate-300">{cnpjDetails.telefone}</strong></span>
                  {/if}
                  {#if cnpjDetails.email}
                    <span>E-mail: <strong class="text-slate-300">{cnpjDetails.email}</strong></span>
                  {/if}
                </div>
              {/if}

              {#if name && cnpjDetails.nome_fantasia && name !== cnpjDetails.nome_fantasia}
                <div class="pt-1.5 border-t border-emerald-500/20 flex items-center justify-between text-[11px]">
                  <span class="text-slate-400">Nome fantasia localizado: <strong class="text-emerald-300">{cnpjDetails.nome_fantasia}</strong></span>
                  <button
                    type="button"
                    onclick={() => { name = cnpjDetails?.nome_fantasia || cnpjDetails?.razao_social || ''; }}
                    class="text-[10px] font-semibold text-emerald-400 hover:text-emerald-300 underline cursor-pointer"
                  >
                    Usar este nome
                  </button>
                </div>
              {/if}
            </div>
          {/if}
        </div>

        <!-- Localização: Busca por CEP e Seleção no Mapa -->
        <div class="p-3.5 bg-[#090d16] border border-[#1b2234] rounded-lg space-y-3">
          <div class="flex items-center justify-between gap-2">
            <span class="text-xs font-medium text-slate-300 flex items-center gap-1.5 shrink-0">
              <MapPin class="w-3.5 h-3.5 text-slate-400" aria-hidden="true" /> Localização & Endereço
            </span>

            <button
              type="button"
              onclick={() => (isMapModalOpen = true)}
              class="text-[11px] font-medium text-emerald-400 hover:text-emerald-300 bg-emerald-500/10 hover:bg-emerald-500/20 px-2.5 py-1 rounded-md border border-emerald-500/25 flex items-center gap-1 transition-colors cursor-pointer shrink-0 focus:outline-none"
              title="Abrir mapa interativo para clicar no local"
            >
              <Map class="w-3 h-3" aria-hidden="true" />
              <span>Mapa</span>
            </button>
          </div>

          <!-- CEP Lookup Row -->
          <div class="space-y-3">
            <div>
              <div class="flex items-center justify-between mb-1">
                <label for="store-cep" class="block text-[11px] text-slate-400">Buscar por CEP</label>
                <span class="text-[10px] text-emerald-400/80 font-normal flex items-center gap-1">
                  <span class="inline-block w-1.5 h-1.5 rounded-full bg-emerald-400"></span>
                  Busca automática ViaCEP
                </span>
              </div>
              <div class="flex items-center gap-2">
                <div class="relative flex-1 min-w-0">
                  <input
                    id="store-cep"
                    name="postal-code"
                    type="text"
                    inputmode="numeric"
                    autocomplete="postal-code"
                    maxlength="9"
                    value={cep}
                    oninput={handleCepInput}
                    onkeydown={(e) => {
                      if (e.key === 'Enter') {
                        e.preventDefault();
                        handleManualCepSearch();
                      }
                    }}
                    placeholder="00000-000"
                    class="w-full px-3 py-2 bg-[#0e131f] border border-[#1b2234] focus:border-emerald-500/60 rounded-lg text-slate-100 text-xs focus:outline-none transition-colors font-mono"
                  />
                </div>
                <button
                  type="button"
                  onclick={handleManualCepSearch}
                  disabled={isSearchingCep || cleanCEP(cep).length !== 8}
                  class="shrink-0 px-3 py-2 bg-[#182030] hover:bg-[#202b40] disabled:opacity-40 text-slate-200 border border-[#26334d] rounded-lg text-xs font-medium transition-colors cursor-pointer flex items-center gap-1.5 focus:outline-none"
                  title="Consultar CEP nos Correios"
                  aria-label="Buscar CEP nos Correios"
                >
                  {#if isSearchingCep}
                    <div class="w-3.5 h-3.5 border-2 border-white border-t-transparent rounded-full animate-spin" aria-hidden="true"></div>
                  {:else}
                    <Search class="w-3.5 h-3.5" aria-hidden="true" />
                  {/if}
                  <span>Buscar</span>
                </button>
              </div>
            </div>

            <div>
              <label for="store-number" class="block text-[11px] text-slate-400 mb-1">Número / Complemento (opcional)</label>
              <input
                id="store-number"
                name="address-line2"
                type="text"
                autocomplete="address-line2"
                bind:value={streetNumber}
                oninput={handleNumberInput}
                placeholder="Ex: 1500, Bloco B ou S/N"
                class="w-full px-3 py-2 bg-[#0e131f] border border-[#1b2234] focus:border-emerald-500/60 rounded-lg text-slate-100 text-xs focus:outline-none transition-colors"
              />
            </div>
          </div>

          {#if cepFeedback}
            <div class="text-[11px] text-emerald-400 flex items-center gap-1" aria-live="polite">
              <CheckCircle class="w-3 h-3 shrink-0" aria-hidden="true" />
              <span>{cepFeedback}</span>
            </div>
          {/if}

          <!-- Address textarea / final input -->
          <div>
            <label for="store-address" class="block text-[11px] text-slate-400 mb-1">Endereço Completo</label>
            <textarea
              id="store-address"
              name="street-address"
              autocomplete="street-address"
              rows="2"
              bind:value={address}
              placeholder="Ex: Av. Paulista, 1000 - Bela Vista, São Paulo - SP"
              class="w-full px-3 py-2 bg-[#0e131f] border border-[#1b2234] focus:border-emerald-500/60 rounded-lg text-slate-100 text-xs focus:outline-none transition-colors"
            ></textarea>
          </div>

          {#if address}
            <div class="flex justify-end">
              <button
                type="button"
                onclick={() => openGoogleMapsSearch(name ? `${name} ${address}` : address)}
                class="text-[11px] text-emerald-400 hover:text-emerald-300 hover:underline flex items-center gap-1 cursor-pointer focus:outline-none rounded"
              >
                <ExternalLink class="w-3 h-3" aria-hidden="true" />
                <span>Conferir no Google Maps</span>
              </button>
            </div>
          {/if}
        </div>

        <div class="flex gap-2">
          {#if editingStore}
            <button
              type="button"
              onclick={cancelEdit}
              class="px-3 py-2 rounded-lg border border-[#1b2234] text-slate-300 hover:bg-[#182030] font-medium text-xs transition-colors cursor-pointer focus:outline-none"
            >
              Cancelar
            </button>
          {/if}
          <button
            type="submit"
            disabled={isSubmitting || !name.trim()}
            class="flex-1 py-2 rounded-lg {editingStore ? 'bg-amber-500 hover:bg-amber-400 text-slate-950 font-semibold' : 'bg-emerald-500 hover:bg-emerald-400 text-slate-950 font-semibold'} disabled:opacity-50 text-xs transition-all cursor-pointer flex items-center justify-center gap-1.5 focus:outline-none focus-visible:ring-2 focus-visible:ring-emerald-400"
          >
            {#if isSubmitting}
              <div class="w-3.5 h-3.5 border-2 border-slate-950 border-t-transparent rounded-full animate-spin" aria-hidden="true"></div>
              <span>Salvando…</span>
            {:else if editingStore}
              <Check class="w-3.5 h-3.5 stroke-[3]" aria-hidden="true" />
              <span>Salvar Alterações</span>
            {:else}
              <span>Salvar Estabelecimento</span>
            {/if}
          </button>
        </div>
      </form>
    </div>

    <!-- Stores Table/Grid -->
    <div class="lg:col-span-2 bg-[#0e131f] border border-[#1b2234] rounded-xl overflow-hidden shadow-xs">
      <div class="p-4 border-b border-[#1b2234] flex justify-between items-center bg-[#090d16]">
        <span class="text-xs font-medium text-slate-400">Lojas Cadastradas ({storeList.length})</span>
      </div>

      {#if loading}
        <div class="p-8 text-center text-slate-400 text-xs sm:text-sm">Carregando estabelecimentos…</div>
      {:else if storeList.length === 0}
        <div class="p-10 text-center text-slate-400 space-y-2">
          <Building2 class="w-8 h-8 text-slate-600 mx-auto" aria-hidden="true" />
          <p class="text-xs sm:text-sm font-semibold text-slate-300">Nenhum estabelecimento cadastrado ainda</p>
          <p class="text-xs text-slate-500 max-w-sm mx-auto">
            Cadastre os supermercados, feiras ou mercearias onde você costuma realizar compras.
          </p>
        </div>
      {:else}
        <div class="divide-y divide-[#182030]">
          {#each storeList as s}
            <div class="p-4 flex items-center justify-between hover:bg-[#131926] transition-colors {editingStore?.id === s.id ? 'bg-[#182030] border-l-2 border-amber-400' : ''}">
              <div class="flex items-center gap-3">
                <div class="h-9 w-9 rounded-lg bg-[#141b29] text-slate-300 flex items-center justify-center font-bold border border-[#212c42] shrink-0">
                  <Building2 class="w-4 h-4" aria-hidden="true" />
                </div>
                <div>
                  <div class="font-semibold text-white text-xs sm:text-sm">
                    {s.name}
                  </div>
                  <div class="text-xs text-slate-400 flex flex-wrap items-center gap-2 mt-0.5">
                    {#if s.cnpj}
                      <span class="font-mono tabular-nums text-slate-500">CNPJ: {s.cnpj}</span>
                    {/if}
                    {#if s.address}
                      <span class="flex items-center gap-1 text-slate-400">
                        <MapPin class="w-3 h-3 text-slate-500 shrink-0" aria-hidden="true" />
                        <span>{s.address}</span>
                      </span>
                      <button
                        onclick={() => openGoogleMapsSearch(`${s.name} ${s.address}`)}
                        class="text-[11px] text-emerald-400 hover:text-emerald-300 hover:underline flex items-center gap-0.5 cursor-pointer ml-1 focus:outline-none rounded"
                        title="Abrir no Google Maps"
                      >
                        <ExternalLink class="w-3 h-3" aria-hidden="true" />
                        <span>Google Maps</span>
                      </button>
                    {/if}
                  </div>
                </div>
              </div>

              {#if auth.isAdmin}
                <div class="flex items-center gap-1.5 shrink-0 ml-2">
                  <button
                    onclick={() => startEdit(s)}
                    class="p-1.5 rounded-md bg-[#182030] hover:bg-amber-500/10 text-slate-400 hover:text-amber-400 transition-colors cursor-pointer focus:outline-none"
                    title="Editar Estabelecimento"
                    aria-label="Editar {s.name}"
                  >
                    <Pencil class="w-3.5 h-3.5" aria-hidden="true" />
                  </button>
                  <button
                    onclick={() => handleDeleteStore(s)}
                    class="p-1.5 rounded-md bg-[#182030] hover:bg-rose-500/10 text-slate-400 hover:text-rose-400 transition-colors cursor-pointer focus:outline-none"
                    title="Excluir Estabelecimento"
                    aria-label="Excluir {s.name}"
                  >
                    <Trash2 class="w-3.5 h-3.5" aria-hidden="true" />
                  </button>
                </div>
              {/if}
            </div>
          {/each}
        </div>
      {/if}
    </div>
  </div>
</div>

{#if isMapModalOpen}
  <LocationPickerModal
    initialAddress={address}
    onselect={handleMapSelect}
    onclose={() => (isMapModalOpen = false)}
  />
{/if}
