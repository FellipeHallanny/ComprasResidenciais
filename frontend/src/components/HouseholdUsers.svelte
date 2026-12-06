<script lang="ts">
  import type { User } from '../types';
  import {
    Users,
    UserPlus,
    Pencil,
    Trash2,
    ShieldAlert,
    CheckCircle,
    Mail,
    Phone,
    AlertCircle,
    X,
    Check,
    Shield,
    Lock,
    Send,
    Unlink,
    Copy,
    Wallet,
    QrCode
  } from '@lucide/svelte';
  import { api } from '../lib/api';
  import { auth } from '../lib/auth.svelte';
  import SettlementView from './SettlementView.svelte';

  interface Props {
    users: User[];
    loading: boolean;
    onrefresh: () => void;
  }

  let { users, loading, onrefresh }: Props = $props();

  const userList = $derived(users ?? []);
  let householdTab = $state<'settlement' | 'users'>('settlement');

  let editingUser = $state<User | null>(null);
  let name = $state('');
  let email = $state('');
  let phone = $state('');
  let role = $state<'ADMIN' | 'MEMBER'>('MEMBER');
  let password = $state('');
  let isBlocked = $state(false);
  let isSubmitting = $state(false);
  let feedbackMessage = $state('');
  let errorMessage = $state('');

  // Telegram Link Modal State
  let telegramModalUser = $state<User | null>(null);
  let telegramToken = $state('');
  let telegramLoading = $state(false);
  let telegramCopied = $state(false);

  // SplitWise & Pix State
  let pixKey = $state('');
  let pixKeyType = $state<'CPF' | 'EMAIL' | 'PHONE' | 'EVP'>('CPF');
  let pixCity = $state('SAO PAULO');
  let splitWeight = $state(1.0);

  function startEdit(user: User) {
    editingUser = user;
    name = user.name;
    email = user.email || '';
    phone = user.phone || '';
    role = user.role || 'MEMBER';
    isBlocked = !!user.is_blocked;
    pixKey = user.pix_key || '';
    pixKeyType = (user.pix_key_type as any) || 'CPF';
    pixCity = user.pix_city || 'SAO PAULO';
    splitWeight = user.split_weight || 1.0;
    password = '';
    errorMessage = '';
    feedbackMessage = '';
  }

  function cancelEdit() {
    editingUser = null;
    name = '';
    email = '';
    phone = '';
    role = 'MEMBER';
    password = '';
    isBlocked = false;
    pixKey = '';
    pixKeyType = 'CPF';
    pixCity = 'SAO PAULO';
    splitWeight = 1.0;
    errorMessage = '';
  }

  async function handleSubmit(e: Event) {
    e.preventDefault();
    if (!name.trim()) {
      errorMessage = 'Informe o nome do morador.';
      return;
    }
    isSubmitting = true;
    errorMessage = '';
    feedbackMessage = '';

    try {
      if (editingUser) {
        // Modo Edição
        await api.updateUser(editingUser.id, {
          name: name.trim(),
          email: email.trim(),
          phone: phone.trim(),
          role,
          is_blocked: isBlocked,
          new_password: password.trim() ? password.trim() : undefined,
        });

        await api.updateUserSplitConfig(editingUser.id, {
          pix_key: pixKey.trim(),
          pix_key_type: pixKeyType,
          pix_city: pixCity.trim() || 'SAO PAULO',
          split_weight: splitWeight > 0 ? splitWeight : 1.0,
        });

        feedbackMessage = 'Morador atualizado com sucesso.';
        cancelEdit();
      } else {
        // Modo Criação
        const newUser = await api.createUser({
          name: name.trim(),
          email: email.trim(),
          phone: phone.trim(),
          password: password.trim(),
          role,
        });

        if (pixKey.trim() || splitWeight !== 1.0) {
          await api.updateUserSplitConfig(newUser.id, {
            pix_key: pixKey.trim(),
            pix_key_type: pixKeyType,
            pix_city: pixCity.trim() || 'SAO PAULO',
            split_weight: splitWeight > 0 ? splitWeight : 1.0,
          });
        }

        name = '';
        email = '';
        phone = '';
        password = '';
        role = 'MEMBER';
        pixKey = '';
        splitWeight = 1.0;
        feedbackMessage = 'Morador cadastrado com sucesso.';
      }
      onrefresh();
    } catch (err: any) {
      errorMessage = err.message || 'Erro ao salvar morador.';
    } finally {
      isSubmitting = false;
    }
  }

  async function handleDeleteUser(user: User) {
    if (!confirm(`Deseja realmente remover o morador "${user.name}"? Caso ele possua compras no histórico, o acesso será desativado para preservar os dados fiscais.`)) {
      return;
    }
    errorMessage = '';
    feedbackMessage = '';

    try {
      const res = await api.deleteUser(user.id);
      feedbackMessage = res.message;
      if (editingUser?.id === user.id) {
        cancelEdit();
      }
      onrefresh();
    } catch (err: any) {
      errorMessage = err.message || 'Falha ao processar morador.';
    }
  }

  async function openTelegramModal(user: User) {
    telegramModalUser = user;
    telegramToken = '';
    telegramLoading = true;
    telegramCopied = false;
    errorMessage = '';
    try {
      const res = await api.generateTelegramToken(user.id);
      telegramToken = res.token;
    } catch (err: any) {
      errorMessage = err.message || 'Falha ao gerar código de vinculação';
      telegramModalUser = null;
    } finally {
      telegramLoading = false;
    }
  }

  function closeTelegramModal() {
    telegramModalUser = null;
    telegramToken = '';
    telegramCopied = false;
  }

  async function copyTelegramToken() {
    if (!telegramToken) return;
    try {
      await navigator.clipboard.writeText(`/vincular ${telegramToken}`);
      telegramCopied = true;
      setTimeout(() => (telegramCopied = false), 2500);
    } catch {
      // fallback
    }
  }

  async function handleUnlinkTelegram(user: User) {
    if (!confirm(`Deseja realmente desvincular o Telegram de "${user.name}"?`)) return;
    try {
      await api.unlinkTelegram(user.id);
      feedbackMessage = `Telegram de "${user.name}" desvinculado com sucesso.`;
      onrefresh();
    } catch (err: any) {
      errorMessage = err.message || 'Falha ao desvincular Telegram';
    }
  }
</script>

<div class="space-y-6">
  <!-- Header bar -->
  <div class="bg-[#0e131f] border border-[#1b2234] p-5 rounded-xl shadow-xs">
    <div class="flex items-center gap-3">
      <div class="h-9 w-9 rounded-lg bg-emerald-500/10 border border-emerald-500/20 text-emerald-400 flex items-center justify-center shrink-0">
        <Users class="w-4 h-4" aria-hidden="true" />
      </div>
      <div>
        <h2 class="text-base sm:text-lg font-semibold text-white">Racha da Casa & Moradores</h2>
        <p class="text-xs text-slate-400 mt-0.5">
          Sem climão no fim do mês: gerencie quem divide o teto e registra compras por cupom ou pelo Telegram
        </p>
      </div>
    </div>
  </div>

  <!-- Sub-Tabs: Rateio & Pix vs Moradores -->
  <div class="flex items-center gap-1 bg-[#090d16] p-1 rounded-xl border border-[#1b2234] w-fit shadow-xs">
    <button
      onclick={() => (householdTab = 'settlement')}
      class="px-4 py-2 rounded-lg text-xs font-semibold flex items-center gap-2 transition-all cursor-pointer {householdTab === 'settlement' ? 'bg-[#182030] text-emerald-400 border border-[#26334d] shadow-sm' : 'text-slate-400 hover:text-white'}"
    >
      <Wallet class="w-3.5 h-3.5" aria-hidden="true" />
      <span>Rateio & Pix ("SplitWise")</span>
    </button>
    <button
      onclick={() => (householdTab = 'users')}
      class="px-4 py-2 rounded-lg text-xs font-semibold flex items-center gap-2 transition-all cursor-pointer {householdTab === 'users' ? 'bg-[#182030] text-emerald-400 border border-[#26334d] shadow-sm' : 'text-slate-400 hover:text-white'}"
    >
      <Users class="w-3.5 h-3.5" aria-hidden="true" />
      <span>Gerenciar Moradores ({userList.length})</span>
    </button>
  </div>

  {#if householdTab === 'settlement'}
    <SettlementView onuserupdated={onrefresh} />
  {:else}
    <!-- Messages -->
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
    <!-- Form to add/edit user (criação exclusiva de ADMIN; MEMBER só edita o próprio perfil) -->
    {#if auth.isAdmin || editingUser}
    <div class="bg-[#0e131f] border border-[#1b2234] p-5 rounded-xl h-fit shadow-xs">
      <div class="flex items-center justify-between mb-4">
        <h3 class="text-xs sm:text-sm font-semibold text-white flex items-center gap-2">
          {#if editingUser}
            <Pencil class="w-4 h-4 text-amber-400" aria-hidden="true" />
            <span>Editar Morador</span>
          {:else}
            <UserPlus class="w-4 h-4 text-emerald-400" aria-hidden="true" />
            <span>Novo Morador</span>
          {/if}
        </h3>
        {#if editingUser}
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
          <label for="user-name" class="block text-xs font-medium text-slate-300 mb-1.5">Nome Completo *</label>
          <input
            id="user-name"
            name="name"
            type="text"
            autocomplete="name"
            bind:value={name}
            placeholder="Ex: Carlos Silva"
            class="w-full px-3 py-2 bg-[#090d16] border border-[#1b2234] focus:border-emerald-500/60 rounded-lg text-slate-100 text-xs focus:outline-none transition-colors"
          />
        </div>

        <div>
          <label for="user-email" class="block text-xs font-medium text-slate-300 mb-1.5">E-mail</label>
          <input
            id="user-email"
            name="email"
            type="email"
            autocomplete="email"
            spellcheck="false"
            bind:value={email}
            placeholder="carlos@email.com"
            class="w-full px-3 py-2 bg-[#090d16] border border-[#1b2234] focus:border-emerald-500/60 rounded-lg text-slate-100 text-xs focus:outline-none transition-colors"
          />
        </div>

        <div>
          <label for="user-phone" class="block text-xs font-medium text-slate-300 mb-1.5">WhatsApp / Telefone</label>
          <div class="relative">
            <input
              id="user-phone"
              name="tel"
              type="tel"
              autocomplete="tel"
              bind:value={phone}
              placeholder="Ex: (11) 98765-4321"
              class="w-full pl-8 pr-3 py-2 bg-[#090d16] border border-[#1b2234] focus:border-emerald-500/60 rounded-lg text-slate-100 text-xs focus:outline-none transition-colors font-mono"
            />
            <Phone class="w-3.5 h-3.5 text-slate-500 absolute left-2.5 top-2.5 pointer-events-none" aria-hidden="true" />
          </div>
          <p class="text-[11px] text-slate-500 mt-1">Usado para receber listas de compras com menor preço.</p>
        </div>

        <div>
          <label for="user-role" class="block text-xs font-medium text-slate-300 mb-1.5">Papel no Sistema</label>
          <select
            id="user-role"
            bind:value={role}
            disabled={!auth.isAdmin}
            class="w-full px-3 py-2 bg-[#090d16] border border-[#1b2234] focus:border-emerald-500/60 rounded-lg text-slate-100 text-xs focus:outline-none transition-colors disabled:opacity-50"
          >
            <option value="MEMBER">Morador (Registra compras e visualiza preços)</option>
            <option value="ADMIN">Administrador (Gestão de moradores e configurações)</option>
          </select>
          {#if !auth.isAdmin}
            <p class="text-[11px] text-slate-500 mt-1">Apenas administradores podem alterar o papel dos usuários.</p>
          {/if}
        </div>

        <div>
          <label for="user-password" class="block text-xs font-medium text-slate-300 mb-1.5">
            {editingUser ? 'Alterar Senha (opcional)' : 'Senha de Acesso'}
          </label>
          <div class="relative">
            <input
              id="user-password"
              name="password"
              type="password"
              autocomplete="new-password"
              bind:value={password}
              placeholder={editingUser ? 'Deixar em branco para manter a atual' : 'Mínimo 6 caracteres'}
              minlength="6"
              class="w-full pl-8 pr-3 py-2 bg-[#090d16] border border-[#1b2234] focus:border-emerald-500/60 rounded-lg text-slate-100 text-xs focus:outline-none transition-colors"
            />
            <Lock class="w-3.5 h-3.5 text-slate-500 absolute left-2.5 top-2.5 pointer-events-none" aria-hidden="true" />
          </div>
        </div>

        <!-- SplitWise & Pix Fields -->
        <div class="pt-2 border-t border-[#1b2234] space-y-3">
          <span class="text-[11px] font-semibold text-emerald-400 uppercase tracking-wider block">Dados Financeiros (Pix & Rateio)</span>

          <div class="grid grid-cols-3 gap-2">
            <div>
              <label for="form-pix-type" class="block text-xs font-medium text-slate-300 mb-1">Tipo Pix</label>
              <select
                id="form-pix-type"
                bind:value={pixKeyType}
                class="w-full px-2 py-2 bg-[#090d16] border border-[#1b2234] focus:border-emerald-500/60 rounded-lg text-slate-100 text-xs focus:outline-none"
              >
                <option value="CPF">CPF</option>
                <option value="EMAIL">E-mail</option>
                <option value="PHONE">Celular</option>
                <option value="EVP">Aleatória</option>
              </select>
            </div>

            <div class="col-span-2">
              <label for="form-pix-key" class="block text-xs font-medium text-slate-300 mb-1">Chave Pix</label>
              <input
                id="form-pix-key"
                type="text"
                bind:value={pixKey}
                placeholder="Chave para receber reembolsos"
                class="w-full px-3 py-2 bg-[#090d16] border border-[#1b2234] focus:border-emerald-500/60 rounded-lg text-slate-100 text-xs font-mono focus:outline-none"
              />
            </div>
          </div>

          <div class="grid grid-cols-2 gap-2">
            <div>
              <label for="form-pix-city" class="block text-xs font-medium text-slate-300 mb-1">Cidade Pix</label>
              <input
                id="form-pix-city"
                type="text"
                maxlength="15"
                bind:value={pixCity}
                placeholder="SAO PAULO"
                class="w-full px-3 py-2 bg-[#090d16] border border-[#1b2234] focus:border-emerald-500/60 rounded-lg text-slate-100 text-xs uppercase focus:outline-none"
              />
            </div>

            <div>
              <label for="form-split-weight" class="block text-xs font-medium text-slate-300 mb-1">Peso no Rateio</label>
              <input
                id="form-split-weight"
                type="number"
                step="0.1"
                min="0.1"
                max="10.0"
                bind:value={splitWeight}
                class="w-full px-3 py-2 bg-[#090d16] border border-[#1b2234] focus:border-emerald-500/60 rounded-lg text-slate-100 text-xs font-bold tabular-nums focus:outline-none"
              />
            </div>
          </div>
        </div>

        {#if editingUser && auth.isAdmin && editingUser.id !== auth.currentUser?.id}
          <div class="pt-2">
            <label class="flex items-center gap-2 cursor-pointer select-none">
              <input
                type="checkbox"
                bind:checked={isBlocked}
                class="rounded bg-[#090d16] border-[#1b2234] text-rose-500 focus:ring-rose-500/20"
              />
              <span class="text-xs text-slate-300">Desativar acesso deste morador</span>
            </label>
            <p class="text-[11px] text-slate-500 mt-1">
              Moradores bloqueados não podem acessar o sistema nem registrar notas pelo bot.
            </p>
          </div>
        {/if}

        <div class="flex items-center gap-2 pt-2">
          {#if editingUser}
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
            class="flex-1 py-2 rounded-lg {editingUser ? 'bg-amber-500 hover:bg-amber-400 text-slate-950 font-semibold' : 'bg-emerald-500 hover:bg-emerald-400 text-slate-950 font-semibold'} disabled:opacity-50 text-xs transition-all cursor-pointer flex items-center justify-center gap-1.5 focus:outline-none focus-visible:ring-2 focus-visible:ring-emerald-400"
          >
            {#if isSubmitting}
              <div class="w-3.5 h-3.5 border-2 border-slate-950 border-t-transparent rounded-full animate-spin" aria-hidden="true"></div>
              <span>Salvando…</span>
            {:else if editingUser}
              <Check class="w-3.5 h-3.5 stroke-[3]" aria-hidden="true" />
              <span>Salvar Alterações</span>
            {:else}
              <span>Cadastrar Morador</span>
            {/if}
          </button>
        </div>
      </form>
    </div>
    {/if}

    <!-- Users Table/List -->
    <div class="{auth.isAdmin || editingUser ? 'lg:col-span-2' : 'lg:col-span-3'} bg-[#0e131f] border border-[#1b2234] rounded-xl overflow-hidden shadow-xs">
      <div class="p-4 border-b border-[#1b2234] flex justify-between items-center bg-[#090d16]">
        <span class="text-xs font-medium text-slate-400">Moradores Registrados ({userList.length})</span>
      </div>

      {#if loading}
        <div class="p-8 text-center text-slate-400 text-xs sm:text-sm">Carregando moradores…</div>
      {:else if userList.length === 0}
        <div class="p-10 text-center text-slate-400 space-y-2">
          <Users class="w-8 h-8 text-slate-600 mx-auto" aria-hidden="true" />
          <p class="text-xs sm:text-sm font-semibold text-slate-300">Nenhum morador cadastrado ainda</p>
          <p class="text-xs text-slate-500 max-w-sm mx-auto">
            Utilize o formulário ao lado para cadastrar as pessoas da casa que realizam compras.
          </p>
        </div>
      {:else}
        <div class="divide-y divide-[#182030]">
          {#each userList as u}
            <div class="p-4 flex items-center justify-between hover:bg-[#131926] transition-colors {editingUser?.id === u.id ? 'bg-[#182030] border-l-2 border-amber-400' : ''}">
              <div class="flex items-center gap-3">
                <div class="h-9 w-9 rounded-lg bg-[#141b29] text-slate-200 border border-[#212c42] flex items-center justify-center font-semibold text-xs shrink-0">
                  {u.name.substring(0, 2).toUpperCase()}
                </div>
                <div>
                  <div class="font-semibold text-white text-xs sm:text-sm flex flex-wrap items-center gap-2">
                    <span>{u.name}</span>

                    {#if u.role === 'ADMIN'}
                      <span class="inline-flex items-center gap-1 px-2 py-0.5 rounded text-[10px] font-semibold bg-amber-500/10 text-amber-400 border border-amber-500/20">
                        <Shield class="w-3 h-3" aria-hidden="true" /> Administrador
                      </span>
                    {:else}
                      <span class="inline-flex items-center gap-1 px-2 py-0.5 rounded text-[10px] font-medium bg-[#141b29] text-slate-400 border border-[#212c42]">
                        Morador
                      </span>
                    {/if}

                    {#if u.telegram_chat_id}
                      <span class="inline-flex items-center gap-1 px-2 py-0.5 rounded text-[10px] font-medium bg-sky-500/10 text-sky-400 border border-sky-500/20" title="Telegram vinculado">
                        <Send class="w-3 h-3" aria-hidden="true" />
                        <span>Telegram {u.telegram_username ? `@${u.telegram_username}` : 'Vinculado'}</span>
                      </span>
                    {/if}

                    {#if u.is_blocked}
                      <span class="inline-flex items-center gap-1 px-2 py-0.5 rounded text-[10px] font-medium bg-rose-500/10 text-rose-400 border border-rose-500/20">
                        <ShieldAlert class="w-3 h-3" aria-hidden="true" /> Inativo
                      </span>
                    {/if}
                  </div>
                  
                  <div class="flex flex-wrap items-center gap-3 mt-1 text-xs text-slate-400">
                    {#if u.email}
                      <div class="flex items-center gap-1">
                        <Mail class="w-3 h-3 text-slate-500" aria-hidden="true" />
                        <span>{u.email}</span>
                      </div>
                    {/if}
                    {#if u.phone}
                      <div class="flex items-center gap-1 text-emerald-400/90 font-mono tabular-nums">
                        <Phone class="w-3 h-3 text-emerald-500" aria-hidden="true" />
                        <span>{u.phone}</span>
                      </div>
                    {/if}
                  </div>
                </div>
              </div>

              <div class="flex items-center gap-1.5 shrink-0 ml-2">
                {#if auth.isAdmin || u.id === auth.currentUser?.id}
                  {#if u.telegram_chat_id}
                    <button
                      onclick={() => handleUnlinkTelegram(u)}
                      class="p-1.5 rounded-md bg-[#182030] hover:bg-rose-500/10 text-slate-400 hover:text-rose-400 transition-colors cursor-pointer focus:outline-none"
                      title="Desvincular Telegram"
                      aria-label="Desvincular Telegram de {u.name}"
                    >
                      <Unlink class="w-3.5 h-3.5" aria-hidden="true" />
                    </button>
                  {:else}
                    <button
                      onclick={() => openTelegramModal(u)}
                      class="p-1.5 rounded-md bg-[#182030] hover:bg-sky-500/10 text-slate-400 hover:text-sky-400 transition-colors cursor-pointer focus:outline-none"
                      title="Conectar ao Bot do Telegram"
                      aria-label="Conectar Telegram para {u.name}"
                    >
                      <Send class="w-3.5 h-3.5" aria-hidden="true" />
                    </button>
                  {/if}

                  <button
                    onclick={() => startEdit(u)}
                    class="p-1.5 rounded-md bg-[#182030] hover:bg-amber-500/10 text-slate-400 hover:text-amber-400 transition-colors cursor-pointer focus:outline-none"
                    title="Editar Morador"
                    aria-label="Editar {u.name}"
                  >
                    <Pencil class="w-3.5 h-3.5" aria-hidden="true" />
                  </button>
                {/if}

                {#if auth.isAdmin && u.id !== auth.currentUser?.id}
                  <button
                    onclick={() => handleDeleteUser(u)}
                    class="p-1.5 rounded-md bg-[#182030] hover:bg-rose-500/10 text-slate-400 hover:text-rose-400 transition-colors cursor-pointer focus:outline-none"
                    title="Remover ou Bloquear"
                    aria-label="Remover ou Bloquear {u.name}"
                  >
                    <Trash2 class="w-3.5 h-3.5" aria-hidden="true" />
                  </button>
                {/if}
              </div>
            </div>
          {/each}
        </div>
      {/if}
    </div>
  </div>
  {/if}
</div>

<!-- Telegram Link Modal -->
{#if telegramModalUser}
  <div class="fixed inset-0 z-50 flex items-center justify-center p-4 bg-black/75 backdrop-blur-xs">
    <div class="bg-[#0e131f] border border-[#1b2234] rounded-2xl max-w-md w-full p-6 space-y-5 shadow-2xl relative">
      <div class="flex items-center justify-between pb-3 border-b border-[#1b2234]">
        <div class="flex items-center gap-2.5">
          <div class="w-8 h-8 rounded-lg bg-sky-500/15 text-sky-400 flex items-center justify-center">
            <Send class="w-4 h-4" aria-hidden="true" />
          </div>
          <h3 class="text-sm font-semibold text-white">Conectar Bot do Telegram</h3>
        </div>
        <button
          onclick={closeTelegramModal}
          class="text-slate-400 hover:text-slate-200 cursor-pointer p-1 rounded-md hover:bg-[#182030]"
          aria-label="Fechar"
        >
          <X class="w-4 h-4" aria-hidden="true" />
        </button>
      </div>

      <div class="space-y-4 text-xs text-slate-300">
        <p>
          Vincule o Telegram de <strong class="text-white">{telegramModalUser.name}</strong> para enviar fotos de notas fiscais, PDFs e áudios diretamente pelo mensageiro.
        </p>

        {#if telegramLoading}
          <div class="py-6 text-center text-slate-400">
            <div class="w-5 h-5 border-2 border-sky-400 border-t-transparent rounded-full animate-spin mx-auto mb-2" aria-hidden="true"></div>
            <span>Gerando código seguro de vinculação…</span>
          </div>
        {:else if telegramToken}
          <div class="p-4 bg-[#090d16] border border-sky-500/30 rounded-xl text-center space-y-2">
            <span class="text-[11px] uppercase tracking-wider text-slate-400">Seu Código de 6 Dígitos</span>
            <div class="text-3xl font-mono font-bold tracking-widest text-sky-400 select-all">
              {telegramToken}
            </div>
            <p class="text-[11px] text-slate-500">Válido por 15 minutos</p>

            <button
              onclick={copyTelegramToken}
              class="mt-2 w-full py-2 px-3 rounded-lg bg-[#141b29] hover:bg-sky-500/15 border border-[#212c42] hover:border-sky-500/40 text-sky-300 flex items-center justify-center gap-1.5 cursor-pointer transition-colors"
            >
              {#if telegramCopied}
                <Check class="w-3.5 h-3.5 text-emerald-400" aria-hidden="true" />
                <span class="text-emerald-400 font-medium">Comando Copiado!</span>
              {:else}
                <Copy class="w-3.5 h-3.5" aria-hidden="true" />
                <span>Copiar Comando <code>/vincular {telegramToken}</code></span>
              {/if}
            </button>
          </div>

          <div class="bg-[#141b29] p-3.5 rounded-lg border border-[#212c42] space-y-2 text-[11px] text-slate-400 leading-relaxed">
            <p class="font-medium text-slate-200">Como conectar:</p>
            <ol class="list-decimal list-inside space-y-1">
              <li>Abra o Telegram e inicie uma conversa com o bot da casa.</li>
              <li>Envie o comando <strong class="text-sky-300 font-mono">/vincular {telegramToken}</strong> (ou apenas o código).</li>
              <li>O bot confirmará a conexão e você já poderá enviar suas notas!</li>
            </ol>
          </div>
        {/if}
      </div>

      <div class="flex justify-end pt-2">
        <button
          onclick={closeTelegramModal}
          class="px-4 py-2 bg-[#141b29] hover:bg-[#1b2234] border border-[#212c42] rounded-lg text-slate-300 text-xs font-medium cursor-pointer transition-colors"
        >
          Concluir
        </button>
      </div>
    </div>
  </div>
{/if}
