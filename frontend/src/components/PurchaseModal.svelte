<script lang="ts">
  import {
    X,
    Upload,
    FileText,
    Key,
    Edit3,
    Plus,
    Trash2,
    Check,
    AlertCircle,
    Search,
    Calendar,
    Store,
    User as UserIcon,
    ArrowRight,
    Camera,
    QrCode,
    CheckCircle2,
    Building2,
    MapPin,
    ShieldCheck,
    Clock,
    Loader2,
    Users
  } from '@lucide/svelte';
  import type { User, Store as StoreType, Purchase, PurchaseItem, CanonicalProduct, CNPJDetails } from '../types';
  import { api } from '../lib/api';
  import { auth } from '../lib/auth.svelte';
  import { searchCNPJ, cleanCNPJ, maskCNPJInput, validateCNPJ } from '../lib/cnpj';
  import QrCodeScannerModal from './QrCodeScannerModal.svelte';
  import {
    parseNfceFromText,
    validateFiscalKeyCheckDigit,
    formatCnpj,
    type ParsedNfceInfo
  } from '../lib/nfce';
  import { getTodayDateInput, toDateInputValue, dateInputToIso } from '../lib/date';

  interface Props {
    users: User[];
    stores: StoreType[];
    initialPurchase?: Purchase | null;
    onclose: () => void;
    onsuccess: (purchase: Purchase) => void;
    ondeletepurchase?: (message?: string) => void;
  }

  let { users, stores, initialPurchase = null, onclose, onsuccess, ondeletepurchase }: Props = $props();

  const userList = $derived(users ?? []);
  const storeList = $derived(stores ?? []);
  const isDraftPurchase = $derived(!!initialPurchase && initialPurchase.status === 'DRAFT');
  const isEditMode = $derived(!!initialPurchase && initialPurchase.status !== 'DRAFT');

  type TabMode = 'upload' | 'sefaz' | 'manual';
  let activeTab = $state<TabMode>('upload');

  // Step: 'input' or 'review'
  let step = $state<'input' | 'review'>('input');
  let draftPurchase = $state<Purchase | null>(null);
  let errorMessage = $state('');
  let isSubmitting = $state(false);

  // --- Upload State ---
  let selectedFile = $state<File | null>(null);
  let filePreview = $state<string | null>(null);

  // --- Sefaz & QR Code Scanner State ---
  let fiscalKey = $state('');
  let isQrScannerOpen = $state(false);
  let scannedFiscalInfo = $state<ParsedNfceInfo | null>(null);

  // --- CNPJ Lookup State ---
  let detectedCnpjStore = $state<CNPJDetails | null>(null);
  let isSearchingFiscalCnpj = $state(false);
  let manualStoreCnpj = $state('');
  let isSearchingManualCnpj = $state(false);
  let manualCnpjWarning = $state('');

  // --- Manual / Review State ---
  let selectedUserId = $state('');
  let selectedStoreId = $state('');
  let customStoreName = $state('');
  let purchaseDate = $state(getTodayDateInput());

  // Items for manual entry or draft review
  let editableItems = $state<PurchaseItem[]>([
    {
      raw_description: '',
      quantity: 1,
      package_size: 1,
      package_unit: 'kg',
      total_price: 0,
      discount: 0,
    }
  ]);

  let extraNoteDiscount = $state(0);
  let isEditingTotalDiscount = $state(false);
  let totalDiscountDraft = $state('0');
  let isShared = $state(true);

  function roundCurrency(val: number): number {
    return Math.round((Number(val) || 0) * 100) / 100;
  }

  // Sincroniza estado a partir de initialPurchase (edição ou confirmação de rascunho vindo da lista)
  let lastLoadedPurchaseId = $state<string | null>(null);

  $effect(() => {
    const current = initialPurchase;
    if (current && current.id && current.id !== lastLoadedPurchaseId) {
      lastLoadedPurchaseId = current.id;
      step = 'review';
      selectedUserId = current.user_id && current.user_id !== '00000000-0000-0000-0000-000000000000' ? current.user_id : '';
      selectedStoreId = current.store_id && current.store_id !== '00000000-0000-0000-0000-000000000000' ? current.store_id : '';
      if (current.purchased_at) {
        purchaseDate = toDateInputValue(current.purchased_at);
      }
      fiscalKey = current.fiscal_key || '';
      isShared = current.is_shared !== false;
      if (current.items && current.items.length > 0) {
        editableItems = current.items.map(it => ({
          ...it,
          quantity: Number(it.quantity) || 1,
          package_size: Number(it.package_size) || 1,
          package_unit: it.package_unit || 'un',
          total_price: Number(it.total_price) || 0,
          discount: Number(it.discount) || 0,
        }));
      }
      extraNoteDiscount = Math.max(0, Number(current.discount) || 0);
    } else if (!current) {
      lastLoadedPurchaseId = null;
    }
  });

  const units = ['kg', 'g', 'L', 'ml', 'un'];

  // --- pgvector Semantic Search for Items ---
  let activeSearchIndex = $state<number | null>(null);
  let searchResults = $state<CanonicalProduct[]>([]);
  let isSearchingProduct = $state(false);
  let searchDebounceTimer: ReturnType<typeof setTimeout> | undefined;
  let itemSearchSeq = 0;

  function handleItemDescriptionInput(idx: number, val: string) {
    if (!editableItems[idx]) return;
    editableItems[idx].raw_description = val;
    editableItems[idx].canonical_product_id = undefined;
    editableItems[idx].canonical_product_name = undefined;
    editableItems[idx].skip_auto_match = false;

    clearTimeout(searchDebounceTimer);
    const reqSeq = ++itemSearchSeq;
    if (!val.trim()) {
      searchResults = [];
      activeSearchIndex = null;
      isSearchingProduct = false;
      return;
    }

    activeSearchIndex = idx;
    isSearchingProduct = true;
    searchDebounceTimer = setTimeout(async () => {
      try {
        const results = await api.searchProducts(val.trim());
        if (reqSeq === itemSearchSeq && activeSearchIndex === idx) {
          searchResults = results;
        }
      } catch (err) {
        if (reqSeq === itemSearchSeq) {
          console.error('Erro na busca semântica pgvector:', err);
        }
      } finally {
        if (reqSeq === itemSearchSeq) {
          isSearchingProduct = false;
        }
      }
    }, 250);
  }

  async function triggerItemSearch(idx: number) {
    if (activeSearchIndex === idx) {
      itemSearchSeq++;
      activeSearchIndex = null;
      isSearchingProduct = false;
      return;
    }
    clearTimeout(searchDebounceTimer);
    const reqSeq = ++itemSearchSeq;
    activeSearchIndex = idx;
    const term = editableItems[idx]?.raw_description?.trim() || '';
    isSearchingProduct = true;
    try {
      const results = await api.searchProducts(term);
      if (reqSeq === itemSearchSeq && activeSearchIndex === idx) {
        searchResults = results;
      }
    } catch (err) {
      if (reqSeq === itemSearchSeq) {
        console.error('Erro na busca semântica pgvector:', err);
      }
    } finally {
      if (reqSeq === itemSearchSeq) {
        isSearchingProduct = false;
      }
    }
  }

  function selectProductForIndex(idx: number, product: CanonicalProduct) {
    if (editableItems[idx]) {
      editableItems[idx].raw_description = product.name;
      if (product.base_unit) {
        const matchedUnit = units.find(u => u.toLowerCase() === product.base_unit.toLowerCase());
        editableItems[idx].package_unit = matchedUnit ?? product.base_unit;
      }
      editableItems[idx].canonical_product_id = product.id;
      editableItems[idx].canonical_product_name = product.name;
      editableItems[idx].skip_auto_match = false;
    }
    activeSearchIndex = null;
  }

  function unlinkCanonicalProduct(idx: number) {
    if (editableItems[idx]) {
      editableItems[idx].canonical_product_id = undefined;
      editableItems[idx].canonical_product_name = undefined;
      editableItems[idx].skip_auto_match = true;
    }
  }

  function handleWindowClick(e: MouseEvent) {
    const target = e.target as HTMLElement | null;
    if (target && !target.closest('.item-search-container')) {
      activeSearchIndex = null;
    }
  }

  // Calculate live normalized price for an item
  function calcNormalized(item: PurchaseItem): number {
    let baseMultiplier = 1;
    const u = (item.package_unit || 'un').toLowerCase();
    if (u === 'g' || u === 'ml') {
      baseMultiplier = 0.001;
    }
    const totalBaseUnits = (item.quantity || 1) * (item.package_size || 1) * baseMultiplier;
    const effectivePrice = Math.max(0, (item.total_price || 0) - (item.discount || 0));
    return totalBaseUnits > 0 ? effectivePrice / totalBaseUnits : effectivePrice;
  }

  const itemsDiscountSum = $derived(
    roundCurrency(
      editableItems.reduce((acc, it) => acc + Math.max(0, Number(it.discount) || 0), 0)
    )
  );

  const totalDiscountAmount = $derived(
    roundCurrency(itemsDiscountSum + Math.max(0, Number(extraNoteDiscount) || 0))
  );

  // Sincroniza o texto exibido no campo "Desconto Total da Nota" sempre que os descontos
  // dos itens ou o desconto adicional mudarem, sem interromper a digitação ativa
  $effect(() => {
    const formatted = String(totalDiscountAmount);
    if (!isEditingTotalDiscount) {
      totalDiscountDraft = formatted;
    }
  });

  function handleTotalDiscountFocus() {
    isEditingTotalDiscount = true;
    totalDiscountDraft = totalDiscountAmount === 0 ? '' : String(totalDiscountAmount);
  }

  function handleTotalDiscountInput(e: Event) {
    const val = (e.target as HTMLInputElement).value;
    totalDiscountDraft = val;
    const parsed = parseFloat(val.replace(',', '.'));
    if (!Number.isNaN(parsed) && parsed >= 0) {
      extraNoteDiscount = roundCurrency(Math.max(0, parsed - itemsDiscountSum));
    } else {
      extraNoteDiscount = 0;
    }
  }

  function handleTotalDiscountBlur() {
    isEditingTotalDiscount = false;
    totalDiscountDraft = String(totalDiscountAmount);
  }

  const reviewTotal = $derived.by(() => {
    const itemsNet = editableItems.reduce((acc, it) => {
      const effectivePrice = Math.max(0, (Number(it.total_price) || 0) - Math.max(0, Number(it.discount) || 0));
      return acc + effectivePrice;
    }, 0);
    return roundCurrency(Math.max(0, itemsNet - Math.max(0, Number(extraNoteDiscount) || 0)));
  });

  // Handle file select
  function handleFileChange(e: Event) {
    const input = e.target as HTMLInputElement;
    if (input.files && input.files[0]) {
      const file = input.files[0];
      selectedFile = file;
      errorMessage = '';

      if (file.type.startsWith('image/')) {
        const reader = new FileReader();
        reader.onload = () => {
          filePreview = reader.result as string;
        };
        reader.readAsDataURL(file);
      } else {
        filePreview = null;
      }
    }
  }

  // Submit Upload
  async function submitUpload() {
    if (!selectedFile) {
      errorMessage = 'Selecione uma imagem ou PDF de cupom fiscal.';
      return;
    }
    isSubmitting = true;
    errorMessage = '';
    try {
      const draft = await api.uploadReceipt(selectedFile);
      draftPurchase = draft;
      if (draft.user_id) selectedUserId = draft.user_id;
      if (draft.store_id) selectedStoreId = draft.store_id;
      if (draft.purchased_at) {
        purchaseDate = toDateInputValue(draft.purchased_at);
      }
      if (draft.items && draft.items.length > 0) {
        editableItems = draft.items.map(it => ({ ...it, discount: Number(it.discount) || 0 }));
      }
      extraNoteDiscount = Math.max(0, Number(draft.discount) || 0);
      step = 'review';
    } catch (err: any) {
      errorMessage = err.message || 'Falha ao processar nota com IA Gemini.';
    } finally {
      isSubmitting = false;
    }
  }

  // Submit SEFAZ Key
  async function submitSefaz() {
    const cleaned = fiscalKey.replace(/\D/g, '');
    if (cleaned.length !== 44) {
      errorMessage = 'A chave fiscal deve conter exatamente 44 dígitos numéricos.';
      return;
    }
    if (!validateFiscalKeyCheckDigit(cleaned)) {
      errorMessage = 'Chave fiscal inválida: o dígito verificador (módulo 11) não confere.';
      return;
    }
    isSubmitting = true;
    errorMessage = '';
    try {
      const draft = await api.processFiscalKey(cleaned);
      draftPurchase = draft;
      if (draft.user_id) selectedUserId = draft.user_id;
      if (draft.store_id) selectedStoreId = draft.store_id;
      if (draft.purchased_at) {
        purchaseDate = toDateInputValue(draft.purchased_at);
      }
      if (draft.items && draft.items.length > 0) {
        editableItems = draft.items.map(it => ({ ...it, discount: Number(it.discount) || 0 }));
      }
      extraNoteDiscount = Math.max(0, Number(draft.discount) || 0);
      step = 'review';
    } catch (err: any) {
      errorMessage = err.message || 'Falha ao consultar chave fiscal no SEFAZ.';
    } finally {
      isSubmitting = false;
    }
  }

  // Sincroniza metadados e seleção de loja quando o usuário edita manualmente a chave fiscal
  function handleFiscalKeyInput(e: Event) {
    const input = e.target as HTMLInputElement;
    const value = input.value;
    fiscalKey = value;
    syncFiscalKeyMetadata(value);
  }

  function syncFiscalKeyMetadata(rawKey: string) {
    const clean = rawKey.replace(/\D/g, '');
    if (clean.length === 44 && validateFiscalKeyCheckDigit(clean)) {
      const parsed = parseNfceFromText(clean);
      scannedFiscalInfo = parsed;
      if (parsed?.storeCnpj) {
        const matched = storeList.find(s => s.cnpj && s.cnpj.replace(/\D/g, '') === parsed.storeCnpj);
        if (matched) {
          selectedStoreId = matched.id;
          detectedCnpjStore = null;
        } else {
          selectedStoreId = '';
          lookupFiscalCnpj(parsed.storeCnpj);
        }
      } else {
        selectedStoreId = '';
        detectedCnpjStore = null;
      }
    } else {
      // Chave em edição, incompleta ou com dígito verificador inválido:
      // descarta metadados e vínculo de loja anterior para não salvar dados incorretos
      scannedFiscalInfo = null;
      selectedStoreId = '';
      detectedCnpjStore = null;
    }
  }

  async function lookupFiscalCnpj(cleanCnpj: string) {
    if (!cleanCnpj || cleanCnpj.length !== 14 || !validateCNPJ(cleanCnpj)) {
      return;
    }
    isSearchingFiscalCnpj = true;
    try {
      const data = await searchCNPJ(cleanCnpj);
      detectedCnpjStore = data;
      if (!customStoreName.trim()) {
        customStoreName = data.nome_fantasia || data.razao_social;
      }
    } catch {
      detectedCnpjStore = null;
    } finally {
      isSearchingFiscalCnpj = false;
    }
  }

  function handleManualStoreCnpjInput(e: Event) {
    const input = e.target as HTMLInputElement;
    const masked = maskCNPJInput(input.value);
    manualStoreCnpj = masked;
    const clean = cleanCNPJ(masked);

    if (clean.length === 14) {
      if (!validateCNPJ(clean)) {
        manualCnpjWarning = 'Dígitos verificadores do CNPJ inválidos (módulo 11).';
        return;
      }
      manualCnpjWarning = '';
      lookupManualCnpj(clean);
    } else {
      manualCnpjWarning = '';
    }
  }

  async function lookupManualCnpj(clean: string) {
    isSearchingManualCnpj = true;
    manualCnpjWarning = '';
    try {
      const data = await searchCNPJ(clean);
      detectedCnpjStore = data;
      customStoreName = data.nome_fantasia || data.razao_social;
    } catch (err: any) {
      manualCnpjWarning = err.message || 'CNPJ não encontrado.';
    } finally {
      isSearchingManualCnpj = false;
    }
  }

  // Handle QR Code Scanner Callback
  function handleQrScan(info: ParsedNfceInfo) {
    scannedFiscalInfo = info;
    fiscalKey = info.formattedKey;
    activeTab = 'sefaz';
    errorMessage = '';

    // Vincula automaticamente se a loja tiver o mesmo CNPJ.
    // Se não houver loja correspondente, busca via OpenCNPJ e preenche customStoreName.
    if (info.storeCnpj) {
      const matched = storeList.find(s => s.cnpj && s.cnpj.replace(/\D/g, '') === info.storeCnpj);
      if (matched) {
        selectedStoreId = matched.id;
        detectedCnpjStore = null;
      } else {
        selectedStoreId = '';
        lookupFiscalCnpj(info.storeCnpj);
      }
    } else {
      selectedStoreId = '';
      detectedCnpjStore = null;
    }
  }

  // Prepare manual purchase
  function proceedToManualReview() {
    if (!selectedUserId) {
      errorMessage = 'Selecione o morador responsável pela compra.';
      return;
    }
    if (!selectedStoreId && !customStoreName.trim()) {
      errorMessage = 'Selecione ou digite o nome do estabelecimento.';
      return;
    }
    errorMessage = '';
    step = 'review';
  }

  function addItem() {
    editableItems.push({
      raw_description: '',
      quantity: 1,
      package_size: 1,
      package_unit: 'kg',
      total_price: 0,
      discount: 0,
    });
  }

  // --- Exclusão de Compra no Modo Edição (Apenas Administrador) ---
  let isDeletingPurchase = $state(false);
  let showDeleteConfirm = $state(false);

  async function handleDeleteCurrentPurchase() {
    if (!auth.isAdmin || !initialPurchase?.id) return;
    isDeletingPurchase = true;
    errorMessage = '';
    try {
      await api.deletePurchase(initialPurchase.id);
      const msg = 'Compra excluída com sucesso pelo administrador!';
      ondeletepurchase?.(msg);
      onclose();
    } catch (err: any) {
      console.error('Falha ao excluir compra:', err);
      errorMessage = err.message || 'Falha ao excluir compra.';
      showDeleteConfirm = false;
    } finally {
      isDeletingPurchase = false;
    }
  }

  function removeItem(index: number) {
    if (editableItems.length > 1) {
      editableItems.splice(index, 1);
      if (activeSearchIndex === index) {
        activeSearchIndex = null;
      }
    } else {
      errorMessage = 'A compra precisa conter pelo menos 1 item. Caso queira descartá-la totalmente, utilize a opção "Excluir Compra".';
    }
  }

  // Final Confirmation / Update
  async function handleConfirmAndSave() {
    if (!selectedUserId) {
      errorMessage = 'Selecione o morador comprador (obrigatório).';
      return;
    }

    if (editableItems.length === 0) {
      errorMessage = 'A compra precisa conter pelo menos 1 item.';
      return;
    }

    for (const it of editableItems) {
      if (!it.raw_description.trim()) {
        errorMessage = 'Todos os itens precisam de uma descrição válida.';
        return;
      }
      if (it.total_price < 0) {
        errorMessage = `Preço inválido para o item "${it.raw_description}".`;
        return;
      }
      if ((it.discount ?? 0) < 0) {
        errorMessage = `Desconto inválido para o item "${it.raw_description}".`;
        return;
      }
    }

    isSubmitting = true;
    errorMessage = '';

    try {
      const cleanKey = fiscalKey.replace(/\D/g, '');
      const currentFiscalInfo = (cleanKey.length === 44 && validateFiscalKeyCheckDigit(cleanKey))
        ? parseNfceFromText(cleanKey)
        : null;

      let finalStoreId = selectedStoreId;
      if (!finalStoreId && customStoreName.trim()) {
        const cnpjToUse = manualStoreCnpj.trim()
          || currentFiscalInfo?.formattedCnpj
          || (currentFiscalInfo?.storeCnpj ? formatCnpj(currentFiscalInfo.storeCnpj) : '');
        const addrToUse = detectedCnpjStore?.formatted_address || '';
        const newStore = await api.createStore(customStoreName.trim(), cnpjToUse, addrToUse);
        finalStoreId = newStore.id;
      }

      const normalizedItems: PurchaseItem[] = editableItems.map(it => ({
        ...it,
        quantity: Number(it.quantity) || 1,
        package_size: Number(it.package_size) || 1,
        total_price: Number(it.total_price) || 0,
        discount: Math.max(0, Number(it.discount) || 0),
      }));

      if (initialPurchase?.id) {
        if (initialPurchase.status === 'DRAFT') {
          // Confirmação de Rascunho existente vindo da listagem
          const payload: Partial<Purchase> = {
            user_id: selectedUserId,
            store_id: finalStoreId || initialPurchase.store_id,
            purchased_at: dateInputToIso(purchaseDate, initialPurchase.purchased_at),
            total_amount: reviewTotal,
            discount: extraNoteDiscount,
            is_shared: isShared,
            items: normalizedItems,
            fiscal_key: cleanKey || initialPurchase.fiscal_key,
            status: 'CONFIRMED',
          };
          const confirmed = await api.confirmPurchase(initialPurchase.id, payload);
          onsuccess(confirmed);
        } else {
          // Modo Edição (Exclusivo Administrador de compra já confirmada)
          const payload: Partial<Purchase> = {
            user_id: selectedUserId,
            store_id: finalStoreId || initialPurchase.store_id,
            purchased_at: dateInputToIso(purchaseDate, initialPurchase.purchased_at),
            total_amount: reviewTotal,
            discount: extraNoteDiscount,
            is_shared: isShared,
            items: normalizedItems,
            fiscal_key: cleanKey || initialPurchase.fiscal_key,
          };
          const updated = await api.updatePurchase(initialPurchase.id, payload);
          onsuccess(updated);
        }
      } else if (draftPurchase?.id) {
        // Confirmação de Rascunho existente
        const payload: Partial<Purchase> = {
          user_id: selectedUserId,
          store_id: finalStoreId || draftPurchase.store_id,
          purchased_at: dateInputToIso(purchaseDate, draftPurchase.purchased_at),
          total_amount: reviewTotal,
          discount: extraNoteDiscount,
          is_shared: isShared,
          items: normalizedItems,
          fiscal_key: cleanKey || draftPurchase.fiscal_key,
        };
        const confirmed = await api.confirmPurchase(draftPurchase.id, payload);
        onsuccess(confirmed);
      } else {
        // Nova compra manual
        const payload: Partial<Purchase> = {
          user_id: selectedUserId,
          store_id: finalStoreId,
          purchased_at: dateInputToIso(purchaseDate),
          total_amount: reviewTotal,
          discount: extraNoteDiscount,
          is_shared: isShared,
          items: normalizedItems,
          fiscal_key: cleanKey,
        };
        const created = await api.createManualPurchase(payload);
        onsuccess(created);
      }
    } catch (err: any) {
      errorMessage = err.message || 'Falha ao salvar compra.';
    } finally {
      isSubmitting = false;
    }
  }
</script>

<svelte:window onclick={handleWindowClick} />

<div class="fixed inset-0 z-50 bg-black/80 backdrop-blur-sm flex items-center justify-center p-4 overflow-y-auto overscroll-contain">
  <div
    role="dialog"
    aria-modal="true"
    aria-labelledby="purchase-modal-title"
    class="bg-[#0e131f] border border-[#232d44] rounded-xl w-full {step === 'review' ? 'max-w-5xl' : 'max-w-4xl'} shadow-2xl overflow-hidden my-8 transition-all"
  >
    <!-- Modal Header -->
    <div class="px-6 py-4 border-b border-slate-800 flex items-center justify-between bg-slate-900/50">
      <div class="flex items-center gap-3">
        <div class="h-9 w-9 rounded-xl {isEditMode ? 'bg-amber-500/10 text-amber-400 border-amber-500/20' : 'bg-emerald-500/10 text-emerald-400 border-emerald-500/20'} flex items-center justify-center border">
          {#if isEditMode}
            <Edit3 class="w-5 h-5 stroke-[2.5]" aria-hidden="true" />
          {:else if step === 'review' || isDraftPurchase}
            <Check class="w-5 h-5 stroke-[2.5]" aria-hidden="true" />
          {:else}
            <FileText class="w-5 h-5" aria-hidden="true" />
          {/if}
        </div>
        <div>
          <div class="flex items-center gap-2">
            <h2 id="purchase-modal-title" class="text-lg font-bold text-white text-pretty">
              {isEditMode ? 'Editar Compra / Nota Fiscal' : ((step === 'review' || isDraftPurchase) ? 'Conferência do Rascunho de Compra' : 'Registrar Nova Compra')}
            </h2>
            {#if isEditMode}
              <span class="inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-[10px] font-bold uppercase tracking-wider bg-amber-500/15 text-amber-300 border border-amber-500/30">
                <ShieldCheck class="w-3 h-3 text-amber-400" aria-hidden="true" />
                Apenas Admin
              </span>
            {:else if isDraftPurchase}
              <span class="inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-[10px] font-bold uppercase tracking-wider bg-amber-500/15 text-amber-300 border border-amber-500/30">
                <Clock class="w-3 h-3 text-amber-400" aria-hidden="true" />
                Rascunho Pendente
              </span>
            {/if}
          </div>
          <p class="text-xs text-slate-400">
            {isEditMode
              ? 'Ajuste valores, quantidades ou itens. O valor total da nota e os preços unitários normalizados serão recalculados automaticamente.'
              : ((step === 'review' || isDraftPurchase) ? 'Revise os itens extraídos e selecione o morador comprador para confirmar a compra' : 'Selecione o método de captura da nota fiscal')}
          </p>
        </div>
      </div>

      <div class="flex items-center gap-2">
        {#if step === 'input'}
          <button
            type="button"
            onclick={() => { isQrScannerOpen = true; }}
            class="px-3 py-1.5 rounded-xl bg-emerald-500/15 hover:bg-emerald-500/25 border border-emerald-500/30 text-emerald-300 text-xs font-semibold flex items-center gap-1.5 transition-colors cursor-pointer focus:outline-none focus-visible:ring-2 focus-visible:ring-emerald-400"
            title="Escanear QR Code da NFC-e"
            aria-label="Escanear QR Code da NFC-e"
          >
            <Camera class="w-3.5 h-3.5" aria-hidden="true" />
            <span class="hidden sm:inline">Ler QR Code</span>
          </button>
        {/if}

        <button
          onclick={onclose}
          class="text-slate-400 hover:text-slate-200 p-2 rounded-lg hover:bg-slate-800 transition-colors cursor-pointer focus:outline-none focus-visible:ring-2 focus-visible:ring-slate-400"
          title="Fechar"
          aria-label="Fechar"
        >
          <X class="w-5 h-5" aria-hidden="true" />
        </button>
      </div>
    </div>

    <!-- Empty Users Notice -->
    {#if userList.length === 0}
      <div class="mx-6 mt-4 p-3.5 rounded-xl bg-amber-500/15 border border-amber-500/30 text-amber-300 text-xs flex items-center gap-2" aria-live="polite">
        <AlertCircle class="w-4 h-4 shrink-0" aria-hidden="true" />
        <span>Nenhum morador cadastrado ainda. Recomendamos cadastrar pelo menos um morador na aba <strong>Moradores</strong> antes de registrar compras.</span>
      </div>
    {/if}

    <!-- Error Banner -->
    {#if errorMessage}
      <div class="mx-6 mt-4 p-3.5 rounded-xl bg-rose-500/15 border border-rose-500/30 text-rose-300 text-xs flex items-center gap-2" aria-live="polite">
        <AlertCircle class="w-4 h-4 shrink-0" aria-hidden="true" />
        <span>{errorMessage}</span>
      </div>
    {/if}

    <div class="p-6">
      {#if step === 'input'}
        <!-- Input Tabs -->
        <div class="flex border-b border-slate-800 mb-6" role="tablist" aria-label="Método de captura da compra">
          <button
            role="tab"
            aria-selected={activeTab === 'upload'}
            onclick={() => { activeTab = 'upload'; errorMessage = ''; }}
            class="flex items-center gap-2 px-5 py-3 font-semibold text-sm border-b-2 transition-colors cursor-pointer focus:outline-none focus-visible:ring-2 focus-visible:ring-emerald-400 {activeTab === 'upload' ? 'border-emerald-500 text-emerald-400' : 'border-transparent text-slate-400 hover:text-slate-200'}"
          >
            <Upload class="w-4 h-4" aria-hidden="true" />
            <span>Upload de Foto / PDF</span>
          </button>

          <button
            role="tab"
            aria-selected={activeTab === 'sefaz'}
            onclick={() => { activeTab = 'sefaz'; errorMessage = ''; }}
            class="flex items-center gap-2 px-5 py-3 font-semibold text-sm border-b-2 transition-colors cursor-pointer focus:outline-none focus-visible:ring-2 focus-visible:ring-emerald-400 {activeTab === 'sefaz' ? 'border-emerald-500 text-emerald-400' : 'border-transparent text-slate-400 hover:text-slate-200'}"
          >
            <Key class="w-4 h-4" aria-hidden="true" />
            <span>Chave SEFAZ / QR Code</span>
          </button>

          <button
            role="tab"
            aria-selected={activeTab === 'manual'}
            onclick={() => { activeTab = 'manual'; errorMessage = ''; }}
            class="flex items-center gap-2 px-5 py-3 font-semibold text-sm border-b-2 transition-colors cursor-pointer focus:outline-none focus-visible:ring-2 focus-visible:ring-emerald-400 {activeTab === 'manual' ? 'border-emerald-500 text-emerald-400' : 'border-transparent text-slate-400 hover:text-slate-200'}"
          >
            <Edit3 class="w-4 h-4" aria-hidden="true" />
            <span>Cadastro Manual (Feiras / Sem Nota)</span>
          </button>
        </div>

        <!-- Tab 1: Upload de Cupom -->
        {#if activeTab === 'upload'}
          <div class="space-y-4">
            <!-- Atalho Rápido para Leitor de QR Code -->
            <div class="flex flex-wrap items-center justify-between gap-3 p-3 bg-slate-950/70 border border-slate-800 rounded-2xl">
              <div class="flex items-center gap-2 text-xs text-slate-300">
                <div class="p-1.5 rounded-lg bg-emerald-500/10 text-emerald-400">
                  <QrCode class="w-4 h-4" aria-hidden="true" />
                </div>
                <span>Tem o cupom físico em mãos com QR Code impresso?</span>
              </div>
              <button
                type="button"
                onclick={() => { isQrScannerOpen = true; }}
                class="px-3.5 py-1.5 rounded-xl bg-emerald-500/15 hover:bg-emerald-500/25 border border-emerald-500/30 text-emerald-300 text-xs font-semibold flex items-center gap-1.5 transition-colors cursor-pointer focus:outline-none focus-visible:ring-2 focus-visible:ring-emerald-400"
              >
                <Camera class="w-3.5 h-3.5" aria-hidden="true" />
                <span>Escanear com a Câmera</span>
              </button>
            </div>

            <div class="border-2 border-dashed border-slate-700 hover:border-emerald-500/60 rounded-2xl p-8 text-center transition-colors bg-slate-950/40 relative">
              <input
                type="file"
                accept="image/*,application/pdf"
                onchange={handleFileChange}
                aria-label="Selecionar imagem ou PDF do cupom fiscal"
                class="absolute inset-0 w-full h-full opacity-0 cursor-pointer"
              />

              {#if filePreview}
                <div class="max-w-xs mx-auto mb-4 rounded-xl overflow-hidden border border-slate-700 shadow-md">
                  <img
                    src={filePreview}
                    alt={selectedFile ? `Pré-visualização do cupom fiscal: ${selectedFile.name}` : 'Pré-visualização do cupom fiscal selecionado'}
                    class="w-full h-44 object-cover"
                    width="320"
                    height="176"
                  />
                </div>
              {:else}
                <div class="w-14 h-14 rounded-2xl bg-emerald-500/10 text-emerald-400 flex items-center justify-center mx-auto mb-3 border border-emerald-500/20">
                  <Upload class="w-7 h-7" aria-hidden="true" />
                </div>
              {/if}

              <h4 class="text-sm font-semibold text-white">
                {selectedFile ? selectedFile.name : 'Arraste ou clique para selecionar a foto ou PDF do cupom'}
              </h4>
              <p class="text-xs text-slate-400 mt-1">
                Suporta fotos tiradas pelo celular (JPG, PNG) ou notas fiscais eletrônicas em PDF.
              </p>
            </div>

            <div class="flex items-center justify-between pt-4">
              <div class="flex items-center gap-2 text-xs text-slate-400">
                <FileText class="w-4 h-4 text-emerald-400" aria-hidden="true" />
                <span>Leitura e conferência automática de itens e valores</span>
              </div>

              <button
                onclick={submitUpload}
                disabled={!selectedFile || isSubmitting}
                class="px-6 py-2.5 rounded-xl bg-emerald-500 hover:bg-emerald-400 disabled:opacity-50 text-slate-950 font-bold text-sm shadow-md transition-colors flex items-center gap-2 cursor-pointer focus:outline-none focus-visible:ring-2 focus-visible:ring-emerald-400"
              >
                {#if isSubmitting}
                  <div class="w-4 h-4 border-2 border-slate-950 border-t-transparent rounded-full animate-spin" aria-hidden="true"></div>
                  <span>Processando documento…</span>
                {:else}
                  <span>Extrair Itens & Revisar</span>
                  <ArrowRight class="w-4 h-4" aria-hidden="true" />
                {/if}
              </button>
            </div>
          </div>
        {/if}

        <!-- Tab 2: Chave SEFAZ / QR Code -->
        {#if activeTab === 'sefaz'}
          <div class="space-y-5 max-w-xl mx-auto py-2">
            <!-- Hero Card: Leitura Instantânea com Câmera -->
            <div class="p-4 rounded-xl bg-[#090d16] border border-[#1b2234] flex flex-col sm:flex-row items-start sm:items-center justify-between gap-4 shadow-lg shadow-emerald-500/5">
              <div class="flex items-start gap-3">
                <div class="h-10 w-10 rounded-2xl bg-emerald-500/20 text-emerald-400 flex items-center justify-center shrink-0 border border-emerald-500/30 mt-0.5 sm:mt-0">
                  <Camera class="w-5 h-5" aria-hidden="true" />
                </div>
                <div>
                  <h4 class="text-sm font-bold text-white flex items-center gap-2">
                    <span>Leitor de QR Code de Cupom</span>
                  </h4>
                  <p class="text-xs text-slate-400 mt-0.5">
                    Aponte a câmera do celular para o QR Code impresso no cupom da SEFAZ para preencher tudo em 1 segundo.
                  </p>
                </div>
              </div>

              <button
                type="button"
                onclick={() => { isQrScannerOpen = true; }}
                class="w-full sm:w-auto px-4 py-2.5 rounded-xl bg-emerald-500 hover:bg-emerald-400 text-slate-950 font-bold text-xs shadow-lg shadow-emerald-500/20 flex items-center justify-center gap-2 cursor-pointer transition-colors shrink-0 hover:scale-[1.02] focus:outline-none focus-visible:ring-2 focus-visible:ring-emerald-400"
              >
                <QrCode class="w-4 h-4 stroke-[2.5]" aria-hidden="true" />
                <span>Abrir Câmera</span>
              </button>
            </div>

            <!-- Card de Confirmação do QR Code Lido (se houver) -->
            {#if scannedFiscalInfo}
              <div class="p-4 rounded-2xl bg-emerald-950/20 border border-emerald-500/40 text-xs space-y-2 animate-in fade-in">
                <div class="flex items-center justify-between">
                  <div class="flex items-center gap-2 text-emerald-400 font-bold">
                    <CheckCircle2 class="w-4 h-4" aria-hidden="true" />
                    <span>QR Code Fiscal Lido com Sucesso</span>
                  </div>
                  <span class="text-[10px] text-slate-400 font-mono">
                    Estado: <strong class="text-emerald-300">{scannedFiscalInfo.stateUf}</strong>
                  </span>
                </div>

                <div class="grid grid-cols-2 gap-2 text-[11px] text-slate-300 pt-1">
                  {#if scannedFiscalInfo.formattedCnpj}
                    <div class="flex items-center gap-1">
                      <Building2 class="w-3.5 h-3.5 text-emerald-400 shrink-0" aria-hidden="true" />
                      <span class="font-mono text-slate-200 tabular-nums">{scannedFiscalInfo.formattedCnpj}</span>
                    </div>
                  {/if}
                  {#if scannedFiscalInfo.issueYearMonth}
                    <div class="flex items-center gap-1">
                      <Calendar class="w-3.5 h-3.5 text-emerald-400 shrink-0" aria-hidden="true" />
                      <span class="tabular-nums">{scannedFiscalInfo.issueYearMonth}</span>
                    </div>
                  {/if}
                </div>

                <!-- Enriquecimento automático do estabelecimento via OpenCNPJ -->
                {#if isSearchingFiscalCnpj}
                  <div class="pt-2 border-t border-emerald-500/20 flex items-center gap-2 text-[11px] text-emerald-400 font-medium">
                    <div class="w-3 h-3 border-2 border-emerald-400 border-t-transparent rounded-full animate-spin" aria-hidden="true"></div>
                    <span>Consultando dados da empresa no OpenCNPJ…</span>
                  </div>
                {:else if detectedCnpjStore}
                  <div class="pt-2 border-t border-emerald-500/20 text-xs space-y-1">
                    <div class="flex items-center gap-1.5 text-emerald-300 font-semibold truncate">
                      <Store class="w-3.5 h-3.5 text-emerald-400 shrink-0" aria-hidden="true" />
                      <span class="truncate">{detectedCnpjStore.nome_fantasia || detectedCnpjStore.razao_social}</span>
                    </div>
                    {#if detectedCnpjStore.formatted_address}
                      <div class="text-[10px] text-slate-300 pl-5 truncate">
                        {detectedCnpjStore.formatted_address}
                      </div>
                    {/if}
                  </div>
                {/if}
              </div>
            {/if}

            <!-- Campo de Input Manual da Chave de 44 Dígitos -->
            <div>
              <label for="sefaz-key-input" class="block text-xs font-semibold uppercase tracking-wider text-slate-300 mb-2">
                Chave de Acesso da NFC-e / NF-e (44 dígitos)
              </label>
              <input
                id="sefaz-key-input"
                name="sefaz-key"
                type="text"
                autocomplete="off"
                maxlength="54"
                bind:value={fiscalKey}
                oninput={handleFiscalKeyInput}
                placeholder="Ex: 3524 0100 0000 0000 0000 6500 1000 0000 0010 0000 0000"
                class="w-full px-4 py-3 bg-slate-950 border border-slate-700 rounded-xl text-slate-100 font-mono text-sm tracking-widest placeholder-slate-600 focus:outline-none focus-visible:ring-2 focus-visible:ring-emerald-500/50"
              />
              {#if fiscalKey.replace(/\D/g, '').length === 44 && !validateFiscalKeyCheckDigit(fiscalKey)}
                <p class="text-xs text-rose-400 mt-1.5 flex items-center gap-1" aria-live="polite">
                  <AlertCircle class="w-3.5 h-3.5 shrink-0" aria-hidden="true" />
                  <span>Dígito verificador inválido (módulo 11). Confira se todos os dígitos foram digitados corretamente.</span>
                </p>
              {:else}
                <p class="text-xs text-slate-500 mt-1.5">
                  Localizada no topo ou rodapé do cupom fiscal próximo ao QR-Code.
                </p>
              {/if}
            </div>

            <div class="pt-2 flex justify-end">
              <button
                onclick={submitSefaz}
                disabled={fiscalKey.replace(/\D/g, '').length !== 44 || !validateFiscalKeyCheckDigit(fiscalKey) || isSubmitting}
                class="px-6 py-2.5 rounded-xl bg-emerald-500 hover:bg-emerald-400 disabled:opacity-50 text-slate-950 font-bold text-sm shadow-md transition-colors flex items-center gap-2 cursor-pointer focus:outline-none focus-visible:ring-2 focus-visible:ring-emerald-400"
              >
                {#if isSubmitting}
                  <div class="w-4 h-4 border-2 border-slate-950 border-t-transparent rounded-full animate-spin" aria-hidden="true"></div>
                  <span>Consultando SEFAZ…</span>
                {:else}
                  <span>Consultar & Revisar</span>
                  <ArrowRight class="w-4 h-4" aria-hidden="true" />
                {/if}
              </button>
            </div>
          </div>
        {/if}

        <!-- Tab 3: Cadastro Manual -->
        {#if activeTab === 'manual'}
          <div class="space-y-5">
            <div class="grid grid-cols-1 sm:grid-cols-3 gap-4">
              <!-- Comprador -->
              <div>
                <label for="manual-buyer-select" class="block text-xs font-semibold text-slate-300 mb-1.5">Morador Comprador *</label>
                <select
                  id="manual-buyer-select"
                  bind:value={selectedUserId}
                  class="w-full px-3 py-2.5 bg-slate-950 border border-slate-700 rounded-xl text-slate-200 text-sm focus:outline-none focus-visible:ring-2 focus-visible:ring-emerald-500/50"
                >
                  <option value="">Selecione o morador…</option>
                  {#each userList as u}
                    <option value={u.id}>{u.name}</option>
                  {/each}
                </select>
              </div>

              <!-- Estabelecimento -->
              <div>
                <label for="manual-store-select" class="block text-xs font-semibold text-slate-300 mb-1.5">Estabelecimento *</label>
                <select
                  id="manual-store-select"
                  bind:value={selectedStoreId}
                  class="w-full px-3 py-2.5 bg-slate-950 border border-slate-700 rounded-xl text-slate-200 text-sm focus:outline-none focus-visible:ring-2 focus-visible:ring-emerald-500/50"
                >
                  <option value="">Selecione da lista…</option>
                  {#each storeList as s}
                    <option value={s.id}>{s.name}</option>
                  {/each}
                </select>
                {#if !selectedStoreId}
                  <div class="space-y-1.5 mt-2">
                    <input
                      type="text"
                      autocomplete="off"
                      aria-label="Nome do estabelecimento avulso"
                      bind:value={customStoreName}
                      placeholder="Ou digite o nome da loja/feira…"
                      class="w-full px-3 py-2 bg-slate-950 border border-slate-700 rounded-xl text-slate-200 text-xs focus:outline-none focus-visible:ring-1 focus-visible:ring-emerald-500"
                    />

                    <!-- CNPJ Opcional com Auto-busca -->
                    <div class="relative flex items-center">
                      <input
                        type="text"
                        inputmode="numeric"
                        maxlength="18"
                        autocomplete="off"
                        aria-label="CNPJ do estabelecimento para busca automática"
                        value={manualStoreCnpj}
                        oninput={handleManualStoreCnpjInput}
                        placeholder="CNPJ (auto-busca OpenCNPJ)"
                        class="w-full pl-2.5 pr-16 py-1.5 bg-slate-950/80 border border-slate-800 rounded-lg text-slate-300 text-[11px] font-mono focus:outline-none focus-visible:ring-1 focus-visible:ring-emerald-500 placeholder:font-sans placeholder:text-slate-500"
                      />
                      {#if isSearchingManualCnpj}
                        <div class="absolute right-2 flex items-center gap-1 text-[10px] text-emerald-400">
                          <div class="w-2.5 h-2.5 border-2 border-emerald-400 border-t-transparent rounded-full animate-spin"></div>
                          <span>Buscando…</span>
                        </div>
                      {/if}
                    </div>

                    {#if manualCnpjWarning}
                      <p class="text-[10px] text-rose-400 flex items-center gap-1">
                        <span>{manualCnpjWarning}</span>
                      </p>
                    {/if}

                    {#if detectedCnpjStore && !selectedStoreId}
                      <div class="p-2 rounded-lg bg-emerald-950/20 border border-emerald-500/30 text-[11px] text-emerald-300">
                        <span class="font-semibold">{detectedCnpjStore.nome_fantasia || detectedCnpjStore.razao_social}</span>
                        {#if detectedCnpjStore.formatted_address}
                          <p class="text-[10px] text-slate-400 truncate">{detectedCnpjStore.formatted_address}</p>
                        {/if}
                      </div>
                    {/if}
                  </div>
                {/if}
              </div>

              <!-- Data -->
              <div>
                <label for="manual-date-input" class="block text-xs font-semibold text-slate-300 mb-1.5">Data da Compra</label>
                <input
                  id="manual-date-input"
                  type="date"
                  bind:value={purchaseDate}
                  class="w-full px-3 py-2.5 bg-slate-950 border border-slate-700 rounded-xl text-slate-200 text-sm focus:outline-none focus-visible:ring-2 focus-visible:ring-emerald-500/50 tabular-nums"
                />
              </div>
            </div>

            <!-- Toggle Compartilhada (Manual) -->
            <div class="flex items-center justify-between p-3 rounded-xl bg-slate-950 border border-slate-800">
              <div class="flex items-center gap-2.5">
                <div class="h-7 w-7 rounded-lg {isShared ? 'bg-emerald-500/10 text-emerald-400' : 'bg-slate-800 text-slate-400'} flex items-center justify-center shrink-0">
                  <Users class="w-3.5 h-3.5" aria-hidden="true" />
                </div>
                <div>
                  <div class="text-xs font-semibold text-slate-200">Compra Compartilhada da Casa</div>
                  <div class="text-[11px] text-slate-400">
                    {isShared ? 'Esta despesa entra no rateio comum do SplitWise' : 'Compra 100% pessoal (não será dividida entre os moradores)'}
                  </div>
                </div>
              </div>
              <label class="relative inline-flex items-center cursor-pointer">
                <input type="checkbox" bind:checked={isShared} class="sr-only peer" />
                <div class="w-10 h-6 bg-slate-800 peer-focus:outline-none rounded-full peer peer-checked:after:translate-x-full peer-checked:after:border-white after:content-[''] after:absolute after:top-[2px] after:left-[2px] after:bg-white after:border-slate-300 after:border after:rounded-full after:h-5 after:w-5 after:transition-all peer-checked:bg-emerald-500"></div>
              </label>
            </div>

            <div class="pt-2 flex justify-end">
              <button
                onclick={proceedToManualReview}
                class="px-6 py-2.5 rounded-xl bg-emerald-500 hover:bg-emerald-400 text-slate-950 font-bold text-sm shadow-md transition-colors flex items-center gap-2 cursor-pointer focus:outline-none focus-visible:ring-2 focus-visible:ring-emerald-400"
              >
                <span>Avançar para Lista de Itens</span>
                <ArrowRight class="w-4 h-4" aria-hidden="true" />
              </button>
            </div>
          </div>
        {/if}

      {:else}
        <!-- Step 2: Tela de Conferência do Rascunho ou Edição de Compra -->
        <div class="space-y-5">
          <!-- Metadata Bar -->
          <div class="p-4 rounded-2xl bg-slate-950 border border-slate-800 grid grid-cols-1 sm:grid-cols-3 gap-4">
            <!-- Morador (Mandatory) -->
            <div>
              <label for="review-buyer-select" class="block text-xs font-semibold text-emerald-400 mb-1 flex items-center gap-1.5">
                <UserIcon class="w-3.5 h-3.5" aria-hidden="true" /> Morador Comprador *
              </label>
              <select
                id="review-buyer-select"
                bind:value={selectedUserId}
                class="w-full px-3 py-2 bg-slate-900 border border-slate-700 rounded-xl text-slate-200 text-sm focus:outline-none focus-visible:ring-2 focus-visible:ring-emerald-500/50"
              >
                <option value="">Selecione o morador da casa…</option>
                {#each userList as u}
                  <option value={u.id}>{u.name}</option>
                {/each}
              </select>
            </div>

            <!-- Estabelecimento -->
            <div>
              <label for="review-store-select" class="block text-xs font-semibold text-slate-400 mb-1 flex items-center gap-1.5">
                <Store class="w-3.5 h-3.5" aria-hidden="true" /> Estabelecimento
              </label>
              <select
                id="review-store-select"
                bind:value={selectedStoreId}
                class="w-full px-3 py-2 bg-slate-900 border border-slate-700 rounded-xl text-slate-200 text-sm focus:outline-none focus-visible:ring-2 focus-visible:ring-emerald-500/50"
              >
                <option value="">Selecione ou mantenha detectado…</option>
                {#each storeList as s}
                  <option value={s.id}>{s.name}</option>
                {/each}
              </select>
            </div>

            <!-- Data -->
            <div>
              <label for="review-date-input" class="block text-xs font-semibold text-slate-400 mb-1 flex items-center gap-1.5">
                <Calendar class="w-3.5 h-3.5" aria-hidden="true" /> Data da Compra
              </label>
              <input
                id="review-date-input"
                type="date"
                bind:value={purchaseDate}
                class="w-full px-3 py-2 bg-slate-900 border border-slate-700 rounded-xl text-slate-200 text-sm focus:outline-none focus-visible:ring-2 focus-visible:ring-emerald-500/50 tabular-nums"
              />
            </div>
          </div>

          <!-- Toggle Compartilhada (Review) -->
          <div class="flex items-center justify-between p-3 rounded-xl bg-slate-950 border border-slate-800">
            <div class="flex items-center gap-2.5">
              <div class="h-7 w-7 rounded-lg {isShared ? 'bg-emerald-500/10 text-emerald-400' : 'bg-slate-800 text-slate-400'} flex items-center justify-center shrink-0">
                <Users class="w-3.5 h-3.5" aria-hidden="true" />
              </div>
              <div>
                <div class="text-xs font-semibold text-slate-200">Compra Compartilhada da Casa</div>
                <div class="text-[11px] text-slate-400">
                  {isShared ? 'Esta despesa entra no rateio comum do SplitWise' : 'Compra 100% pessoal (não será dividida entre os moradores)'}
                </div>
              </div>
            </div>
            <label class="relative inline-flex items-center cursor-pointer">
              <input type="checkbox" bind:checked={isShared} class="sr-only peer" />
              <div class="w-10 h-6 bg-slate-800 peer-focus:outline-none rounded-full peer peer-checked:after:translate-x-full peer-checked:after:border-white after:content-[''] after:absolute after:top-[2px] after:left-[2px] after:bg-white after:border-slate-300 after:border after:rounded-full after:h-5 after:w-5 after:transition-all peer-checked:bg-emerald-500"></div>
            </label>
          </div>

          <!-- Items Table -->
          <div>
            <div class="flex items-center justify-between mb-2">
              <div class="flex items-center gap-2">
                <span class="text-xs font-bold text-slate-300 uppercase tracking-wider">
                  Itens da Compra (<span class="tabular-nums">{editableItems.length}</span>)
                </span>
                <span class="text-[10px] px-2 py-0.5 rounded bg-[#141b29] text-slate-400 border border-[#212c42] font-medium flex items-center gap-1">
                  <Check class="w-3 h-3" aria-hidden="true" /> Vinculação ao catálogo
                </span>
              </div>
              <button
                onclick={addItem}
                class="text-xs font-semibold text-emerald-400 hover:text-emerald-300 flex items-center gap-1 cursor-pointer focus:outline-none focus-visible:ring-1 focus-visible:ring-emerald-400 rounded px-1"
              >
                <Plus class="w-3.5 h-3.5" aria-hidden="true" /> Adicionar Item
              </button>
            </div>

            <div class="border border-slate-800 rounded-2xl min-h-[300px] max-h-96 overflow-auto">
              <table class="w-full text-left text-xs">
                <thead class="bg-slate-950 text-slate-400 uppercase font-semibold border-b border-slate-800 sticky top-0 z-20">
                  <tr>
                    <th class="px-3 py-2.5 min-w-[210px]">Descrição do Item</th>
                    <th class="px-2.5 py-2.5 w-24 min-w-[88px] text-right">Qtd</th>
                    <th class="px-2.5 py-2.5 w-24 min-w-[88px] text-right">Emb. (Tam)</th>
                    <th class="px-2.5 py-2.5 w-20 min-w-[76px]">Unidade</th>
                    <th class="px-2.5 py-2.5 w-28 min-w-[104px] text-right">Preço Total (R$)</th>
                    <th class="px-2.5 py-2.5 w-24 min-w-[96px] text-right">Desconto (R$)</th>
                    <th class="px-3 py-2.5 w-32 min-w-[112px] text-right whitespace-nowrap">Preço Normalizado</th>
                    <th class="px-2 py-2.5 w-10 text-center"></th>
                  </tr>
                </thead>
                <tbody class="divide-y divide-slate-800">
                  {#each editableItems as item, idx}
                    {@const norm = calcNormalized(item)}
                    <tr class="hover:bg-slate-900/50">
                      <!-- Descrição com Autocomplete Semântico pgvector -->
                      <td class="px-3 py-2 relative item-search-container">
                        <div class="flex items-center gap-1.5">
                          <input
                            type="text"
                            bind:value={item.raw_description}
                            oninput={(e) => handleItemDescriptionInput(idx, (e.target as HTMLInputElement).value)}
                            placeholder="Nome / Descrição do item…"
                            autocomplete="off"
                            aria-label="Descrição do item {idx + 1}"
                            class="w-full px-2 py-1 bg-slate-950 border border-slate-700 rounded text-slate-100 text-xs focus:outline-none focus-visible:ring-1 focus-visible:ring-emerald-500"
                          />
                          <button
                            type="button"
                            onclick={() => triggerItemSearch(idx)}
                            class="p-1 rounded bg-slate-900 border border-slate-700 hover:bg-slate-800 text-slate-400 hover:text-emerald-400 transition-colors cursor-pointer shrink-0"
                            title="Buscar produto canônico similar"
                            aria-label="Buscar produto canônico para item {idx + 1}"
                          >
                            <Search class="w-3 h-3" aria-hidden="true" />
                          </button>
                        </div>

                        <!-- Badge de Produto Canônico Vinculado -->
                        {#if item.canonical_product_id}
                          <div class="mt-1 flex items-center gap-1.5 text-[10px] text-emerald-400">
                            <span class="w-1.5 h-1.5 rounded-full bg-emerald-500 shrink-0"></span>
                            <span class="truncate max-w-[200px]" title={item.canonical_product_name || 'Vinculado ao catálogo'}>
                              {item.canonical_product_name ? `Vinculado: ${item.canonical_product_name}` : 'Vinculado ao catálogo'}
                            </span>
                            <button
                              type="button"
                              onclick={() => unlinkCanonicalProduct(idx)}
                              class="text-slate-500 hover:text-rose-400 transition-colors cursor-pointer shrink-0 p-0.5 rounded"
                              title="Desvincular deste produto do catálogo"
                              aria-label="Desvincular produto do catálogo do item {idx + 1}"
                            >
                              <X class="w-2.5 h-2.5" aria-hidden="true" />
                            </button>
                          </div>
                        {:else if item.skip_auto_match}
                          <div class="mt-1 flex items-center gap-1.5 text-[10px] text-amber-400">
                            <span class="w-1.5 h-1.5 rounded-full bg-amber-400 shrink-0"></span>
                            <span>Será cadastrado como novo produto</span>
                          </div>
                        {/if}

                        <!-- Dropdown de Sugestões Semânticas -->
                        {#if activeSearchIndex === idx}
                          <div class="absolute left-3 right-3 top-full mt-1 bg-slate-900 border border-slate-700 rounded-xl shadow-2xl z-50 max-h-48 overflow-y-auto">
                            <div class="p-2 border-b border-slate-800 flex items-center justify-between text-[11px] text-slate-400">
                              <span class="font-semibold flex items-center gap-1">
                                <Search class="w-3 h-3 text-emerald-400" aria-hidden="true" /> Produtos Semelhantes
                              </span>
                              {#if isSearchingProduct}
                                <span class="animate-pulse text-emerald-400">Buscando…</span>
                              {/if}
                            </div>
                            {#if searchResults.length === 0 && !isSearchingProduct}
                              <div class="p-3 text-center text-slate-500 text-[11px]">
                                Nenhum produto canônico semelhante. Um novo será categorizado automaticamente.
                              </div>
                            {:else}
                              {#each searchResults as prod}
                                <button
                                  type="button"
                                  onclick={() => selectProductForIndex(idx, prod)}
                                  class="w-full text-left px-3 py-2 hover:bg-emerald-500/10 border-b border-slate-800/50 last:border-b-0 flex items-center justify-between cursor-pointer transition-colors"
                                >
                                  <div>
                                    <div class="text-xs font-semibold text-slate-200">{prod.name}</div>
                                    <div class="text-[10px] text-slate-500">{prod.category} • Unidade base: {prod.base_unit}</div>
                                  </div>
                                  <span class="text-[10px] text-emerald-400 font-medium">Selecionar</span>
                                </button>
                              {/each}
                            {/if}
                          </div>
                        {/if}
                      </td>

                      <td class="px-2.5 py-2">
                        <input
                          type="number"
                          step="any"
                          min="0.01"
                          autocomplete="off"
                          aria-label="Quantidade do item {idx + 1}"
                          bind:value={item.quantity}
                          class="w-full min-w-[68px] px-2 py-1 bg-slate-950 border border-slate-700 rounded text-slate-100 text-xs text-right font-mono focus:outline-none focus-visible:ring-1 focus-visible:ring-emerald-500 tabular-nums [appearance:textfield] [&::-webkit-outer-spin-button]:appearance-none [&::-webkit-inner-spin-button]:appearance-none"
                        />
                      </td>
                      <td class="px-2.5 py-2">
                        <input
                          type="number"
                          step="any"
                          min="0.01"
                          autocomplete="off"
                          aria-label="Tamanho da embalagem do item {idx + 1}"
                          bind:value={item.package_size}
                          class="w-full min-w-[68px] px-2 py-1 bg-slate-950 border border-slate-700 rounded text-slate-100 text-xs text-right font-mono focus:outline-none focus-visible:ring-1 focus-visible:ring-emerald-500 tabular-nums [appearance:textfield] [&::-webkit-outer-spin-button]:appearance-none [&::-webkit-inner-spin-button]:appearance-none"
                        />
                      </td>
                      <td class="px-2.5 py-2">
                        <select
                          bind:value={item.package_unit}
                          aria-label="Unidade do item {idx + 1}"
                          class="w-full px-2 py-1 bg-slate-950 border border-slate-700 rounded text-slate-100 text-xs focus:outline-none focus-visible:ring-1 focus-visible:ring-emerald-500"
                        >
                          {#each units as u}
                            <option value={u}>{u}</option>
                          {/each}
                        </select>
                      </td>
                      <td class="px-2.5 py-2 text-right">
                        <input
                          type="number"
                          step="0.01"
                          min="0"
                          autocomplete="off"
                          aria-label="Preço total do item {idx + 1}"
                          bind:value={item.total_price}
                          class="w-full min-w-[80px] px-2 py-1 bg-slate-950 border border-slate-700 rounded text-slate-100 text-xs text-right font-mono focus:outline-none focus-visible:ring-1 focus-visible:ring-emerald-500 tabular-nums [appearance:textfield] [&::-webkit-outer-spin-button]:appearance-none [&::-webkit-inner-spin-button]:appearance-none"
                        />
                      </td>
                      <td class="px-2.5 py-2 text-right">
                        <input
                          type="number"
                          step="0.01"
                          min="0"
                          autocomplete="off"
                          aria-label="Desconto do item {idx + 1}"
                          bind:value={item.discount}
                          placeholder="0,00"
                          class="w-full min-w-[74px] px-2 py-1 bg-slate-950 border border-amber-700/40 rounded text-amber-300 text-xs text-right font-mono focus:outline-none focus-visible:ring-1 focus-visible:ring-amber-500 tabular-nums placeholder-slate-600 [appearance:textfield] [&::-webkit-outer-spin-button]:appearance-none [&::-webkit-inner-spin-button]:appearance-none"
                        />
                      </td>
                      <td class="px-3 py-2 text-right font-mono font-bold text-emerald-400 tabular-nums whitespace-nowrap">
                        {new Intl.NumberFormat('pt-BR', { style: 'currency', currency: 'BRL' }).format(norm)}
                        <span class="text-[10px] text-slate-400 font-normal">/{item.package_unit === 'g' ? 'kg' : (item.package_unit === 'ml' ? 'L' : item.package_unit)}</span>
                      </td>
                      <td class="px-2 py-2 text-center">
                        <button
                          onclick={() => removeItem(idx)}
                          disabled={editableItems.length === 1}
                          class="text-slate-500 hover:text-rose-400 disabled:opacity-20 transition-colors cursor-pointer p-1 rounded focus:outline-none focus-visible:ring-1 focus-visible:ring-rose-400"
                          title="Remover item"
                          aria-label="Remover item {idx + 1}"
                        >
                          <Trash2 class="w-3.5 h-3.5" aria-hidden="true" />
                        </button>
                      </td>
                    </tr>
                  {/each}
                </tbody>
              </table>
            </div>
          </div>

          <!-- Desconto Total da Nota -->
          <div class="flex items-center justify-between gap-4 px-1 pb-2">
            <div>
              <label for="discount-total-input" class="text-xs font-semibold text-amber-400 flex items-center gap-1.5">
                <span>🏷️</span>
                Desconto Total da Nota (R$)
              </label>
              {#if itemsDiscountSum > 0}
                <p class="text-[11px] text-slate-400 mt-0.5 tabular-nums">
                  Itens: {new Intl.NumberFormat('pt-BR', { style: 'currency', currency: 'BRL' }).format(itemsDiscountSum)}
                  {#if extraNoteDiscount > 0}
                    <span> + Adicional da nota: {new Intl.NumberFormat('pt-BR', { style: 'currency', currency: 'BRL' }).format(extraNoteDiscount)}</span>
                  {:else}
                    <span class="text-slate-500"> (somado automaticamente; informe um valor maior para desconto adicional)</span>
                  {/if}
                </p>
              {/if}
            </div>
            <div class="flex items-center gap-2 shrink-0">
              <input
                id="discount-total-input"
                type="number"
                step="0.01"
                min={itemsDiscountSum}
                autocomplete="off"
                value={totalDiscountDraft}
                onfocus={handleTotalDiscountFocus}
                oninput={handleTotalDiscountInput}
                onblur={handleTotalDiscountBlur}
                placeholder="0,00"
                class="w-32 px-3 py-1.5 bg-slate-950 border border-amber-700/40 rounded-lg text-amber-300 text-sm text-right font-mono focus:outline-none focus-visible:ring-1 focus-visible:ring-amber-500 tabular-nums placeholder-slate-600 [appearance:textfield] [&::-webkit-outer-spin-button]:appearance-none [&::-webkit-inner-spin-button]:appearance-none"
              />
            </div>
          </div>

          <!-- Total Footer & Save -->
          <div class="flex flex-col sm:flex-row items-center justify-between gap-4 pt-3 border-t border-slate-800">
            <div>
              <span class="text-xs text-slate-400 uppercase font-semibold">Valor Total Calculado:</span>
              <div class="text-2xl font-black text-white font-mono tracking-tight tabular-nums">
                {new Intl.NumberFormat('pt-BR', { style: 'currency', currency: 'BRL' }).format(reviewTotal)}
              </div>
              {#if totalDiscountAmount > 0}
                <div class="text-xs text-amber-400 flex items-center gap-1 mt-0.5">
                  <span>-{new Intl.NumberFormat('pt-BR', { style: 'currency', currency: 'BRL' }).format(totalDiscountAmount)}</span>
                  <span class="text-slate-500">em descontos aplicados</span>
                </div>
              {/if}
            </div>

            <div class="flex items-center gap-3">
              {#if (isEditMode || isDraftPurchase) && auth.isAdmin}
                <button
                  type="button"
                  onclick={() => { showDeleteConfirm = true; }}
                  disabled={isSubmitting || isDeletingPurchase}
                  class="px-4 py-2.5 rounded-xl border border-rose-500/30 text-rose-400 hover:bg-rose-500/15 text-xs font-semibold transition-colors flex items-center gap-1.5 cursor-pointer focus:outline-none focus-visible:ring-2 focus-visible:ring-rose-400 disabled:opacity-50"
                  title="Excluir permanentemente esta compra do sistema"
                >
                  <Trash2 class="w-3.5 h-3.5" aria-hidden="true" />
                  <span>Excluir Compra</span>
                </button>
              {/if}

              {#if isEditMode || isDraftPurchase}
                <button
                  type="button"
                  onclick={onclose}
                  class="px-4 py-2.5 rounded-xl border border-slate-700 text-slate-300 hover:bg-slate-800 text-xs font-semibold transition-colors cursor-pointer focus:outline-none focus-visible:ring-2 focus-visible:ring-slate-400"
                >
                  Cancelar
                </button>
              {:else}
                <button
                  type="button"
                  onclick={() => { step = 'input'; }}
                  class="px-4 py-2.5 rounded-xl border border-slate-700 text-slate-300 hover:bg-slate-800 text-xs font-semibold transition-colors cursor-pointer focus:outline-none focus-visible:ring-2 focus-visible:ring-slate-400"
                >
                  Voltar
                </button>
              {/if}

              <button
                type="button"
                onclick={handleConfirmAndSave}
                disabled={isSubmitting || !selectedUserId}
                class="px-6 py-2.5 rounded-xl {isEditMode ? 'bg-amber-500 hover:bg-amber-400 text-slate-950 shadow-amber-500/20' : 'bg-emerald-500 hover:bg-emerald-400 text-slate-950 shadow-emerald-500/20'} disabled:opacity-50 font-bold text-sm shadow-lg transition-colors flex items-center gap-2 cursor-pointer focus:outline-none focus-visible:ring-2 focus-visible:ring-emerald-400"
              >
                {#if isSubmitting}
                  <div class="w-4 h-4 border-2 border-slate-950 border-t-transparent rounded-full animate-spin" aria-hidden="true"></div>
                  <span>{isEditMode ? 'Salvando alterações…' : 'Salvando compra…'}</span>
                {:else}
                  <Check class="w-4 h-4 stroke-[3]" aria-hidden="true" />
                  <span>{isEditMode ? 'Salvar Alterações da Compra' : 'Confirmar e Salvar Compra'}</span>
                {/if}
              </button>
            </div>
          </div>
        </div>
      {/if}
    </div>
  </div>
</div>

<!-- Modal Flutuante do Scanner de QR Code -->
{#if isQrScannerOpen}
  <QrCodeScannerModal
    onclose={() => { isQrScannerOpen = false; }}
    onscan={handleQrScan}
  />
{/if}

<!-- Confirmation Modal: Excluir Compra no Modal de Edição (Apenas Administrador) -->
{#if showDeleteConfirm && initialPurchase}
  <div class="fixed inset-0 z-60 bg-black/85 backdrop-blur-xs flex items-center justify-center p-4 overscroll-contain">
    <div
      role="alertdialog"
      aria-modal="true"
      aria-labelledby="modal-delete-purchase-title"
      class="bg-[#0e131f] border border-rose-500/30 rounded-xl w-full max-w-md shadow-2xl p-5 space-y-4"
    >
      <div class="flex items-start gap-3">
        <div class="w-10 h-10 rounded-full bg-rose-500/10 border border-rose-500/20 flex items-center justify-center shrink-0">
          <Trash2 class="w-5 h-5 text-rose-400" aria-hidden="true" />
        </div>
        <div class="space-y-1">
          <h3 id="modal-delete-purchase-title" class="text-base font-semibold text-white">
            Excluir Compra Permanentemente?
          </h3>
          <p class="text-xs text-slate-400">
            Esta ação é irreversível e excluirá esta nota fiscal e todos os seus itens do sistema. Apenas administradores têm permissão para esta ação.
          </p>
        </div>
      </div>

      <div class="p-3 bg-[#090d16] rounded-lg border border-[#1b2234] text-xs space-y-1.5">
        <div class="flex justify-between">
          <span class="text-slate-400">Total da Compra:</span>
          <span class="text-emerald-400 font-mono font-bold">{new Intl.NumberFormat('pt-BR', { style: 'currency', currency: 'BRL' }).format(reviewTotal)}</span>
        </div>
        <div class="flex justify-between">
          <span class="text-slate-400">Quantidade de Itens:</span>
          <span class="text-white font-medium">{editableItems.length}</span>
        </div>
      </div>

      <div class="flex items-center justify-end gap-2.5 pt-2">
        <button
          type="button"
          disabled={isDeletingPurchase}
          onclick={() => showDeleteConfirm = false}
          class="px-4 py-2 rounded-lg bg-[#182030] hover:bg-[#202b40] text-slate-300 hover:text-white text-xs font-medium transition-colors cursor-pointer disabled:opacity-50"
        >
          Cancelar
        </button>
        <button
          type="button"
          disabled={isDeletingPurchase}
          onclick={handleDeleteCurrentPurchase}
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
