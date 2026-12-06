export interface User {
  id: string;
  name: string;
  email?: string;
  phone?: string;
  role: 'ADMIN' | 'MEMBER';
  is_blocked: boolean;
  telegram_chat_id?: number;
  telegram_username?: string;
  pix_key?: string;
  pix_key_type?: 'CPF' | 'EMAIL' | 'PHONE' | 'EVP';
  pix_city?: string;
  split_weight?: number;
  created_at: string;
  updated_at: string;
}

export interface LoginResponse {
  token: string;
  user: User;
}

export interface AuthStatusResponse {
  has_admin: boolean;
}

export interface Store {
  id: string;
  name: string;
  cnpj?: string;
  address?: string;
  created_at: string;
  updated_at: string;
}

export interface CNPJDetails {
  cnpj: string;
  formatted_cnpj: string;
  razao_social: string;
  nome_fantasia?: string;
  situacao_cadastral?: string;
  data_situacao_cadastral?: string;
  matriz_filial?: string;
  tipo_logradouro?: string;
  logradouro?: string;
  numero?: string;
  complemento?: string;
  bairro?: string;
  cep?: string;
  formatted_cep?: string;
  uf?: string;
  municipio?: string;
  formatted_address: string;
  telefone?: string;
  email?: string;
  cnae_principal?: string;
}

export interface CEPDetails {
  cep: string;
  formatted_cep: string;
  logradouro: string;
  complemento?: string;
  bairro: string;
  localidade: string;
  uf: string;
  estado?: string;
  regiao?: string;
  ibge?: string;
  ddd?: string;
  formatted_address: string;
}

export type PurchaseStatus = 'DRAFT' | 'CONFIRMED';
export type PurchaseOrigin = 'MANUAL' | 'LLM' | 'LLM_UPLOAD' | 'SEFAZ' | 'VOICE' | 'TELEGRAM';

export interface PurchaseItem {
  id?: string;
  purchase_id?: string;
  raw_description: string;
  quantity: number;
  package_size: number;
  package_unit: string;
  total_units?: number;
  total_price: number;
  unit_price?: number;
  normalized_price?: number;
  discount?: number; // desconto no item (R$)
  canonical_product_id?: string;
  canonical_product_name?: string;
  skip_auto_match?: boolean;
  created_at?: string;
}

export interface Purchase {
  id: string;
  user_id: string;
  store_id: string;
  total_amount: number;
  purchased_at: string;
  status: PurchaseStatus;
  origin: PurchaseOrigin;
  fiscal_key?: string;
  discount?: number; // desconto total da nota (R$)
  is_shared?: boolean; // Se entra no rateio da casa
  created_at: string;
  updated_at: string;
  items?: PurchaseItem[];
  user?: User;
  store?: Store;
}

export interface CanonicalProduct {
  id: string;
  name: string;
  category: string;
  base_unit: string;
  created_at: string;
  updated_at: string;
}

export interface RecentItemPurchase {
  purchase_id: string;
  purchased_at: string;
  store_name: string;
  buyer_name: string;
  raw_description: string;
  package_info: string;
  normalized_price: number;
  total_price: number;
}

export interface PriceComparisonView {
  canonical_product_id: string;
  product_name: string;
  base_unit: string;
  lowest_price_per_unit: number;
  highest_price_per_unit: number;
  average_price_per_unit: number;
  cheapest_store_name: string;
  cheapest_purchase_date: string;
  max_savings_percentage: number;
  best_month_period: string;
  recent_purchases: RecentItemPurchase[];
}

export interface PeriodMetric {
  period_label: string;
  average_price: number;
  total_count: number;
}

export interface MonthlyPriceOscillation {
  canonical_product_id: string;
  product_name: string;
  base_unit: string;
  periods: PeriodMetric[];
}

export interface StoreShareMetric {
  store_name: string;
  total_spent: number;
  percentage: number;
}

export interface GlobalSummaryView {
  current_month_total: number;
  total_purchases: number;
  spending_by_user: Record<string, number>;
  top_stores: StoreShareMetric[];
}

export interface CatalogItemView {
  id: string;
  name: string;
  category: string;
  base_unit: string;
  lowest_price_per_unit: number;
  cheapest_store_name: string;
  cheapest_store_id?: string;
  cheapest_store_address?: string;
  cheapest_package_info?: string;
  cheapest_purchase_date?: string;
  last_purchased_at?: string;
  created_at?: string;
  total_purchases: number;
}

export interface SelectedShoppingItem {
  product: CatalogItemView;
  desired_quantity: number;
}

export interface ShoppingListItem {
  id: string;
  product_id?: string;
  name: string;
  quantity: number;
  unit: string;
  completed: boolean;
  notes?: string;
  store_name?: string;
  estimated_price?: number;
}

export interface DeletePurchaseResponse {
  message: string;
  id: string;
}

export interface DeletePurchaseItemResponse {
  message: string;
  purchase: Purchase;
}

export type PantryItemStatus = 'IN_STOCK' | 'RUNNING_LOW' | 'OUT_OF_STOCK';

export interface PantryItemView {
  id: string;
  canonical_product_id: string;
  product_name: string;
  category: string;
  base_unit: string;
  status: PantryItemStatus;
  is_monitored: boolean;
  avg_cycle_days?: number;
  daily_consumption_rate?: number;
  last_purchase_quantity?: number;
  last_purchased_at?: string;
  predicted_depletion_at?: string;
  days_remaining?: number;
  alert_threshold_days: number;
  lowest_price_per_unit: number;
  cheapest_store_name: string;
  cheapest_package_info?: string;
  total_purchases: number;
}

export interface SettlementTransfer {
  id: string;
  from_user_id: string;
  from_user_name: string;
  to_user_id: string;
  to_user_name: string;
  amount: number;
  transferred_at: string;
  payment_method: string;
  tx_id?: string;
  notes?: string;
  created_by_user_id?: string;
  created_at: string;
}

export interface SuggestedTransfer {
  from_user_id: string;
  from_user_name: string;
  to_user_id: string;
  to_user_name: string;
  amount: number;
  pix_key: string;
  pix_key_type: string;
  pix_payload: string;
  pix_qr_code_svg?: string;
}

export interface UserBalanceDetail {
  user_id: string;
  user_name: string;
  split_weight: number;
  share_percentage: number;
  total_paid: number;
  fair_share: number;
  net_transfers: number;
  current_balance: number;
  pix_key?: string;
  pix_key_type?: string;
  pix_city?: string;
}

export interface HouseholdBalanceView {
  total_shared_spent: number;
  user_balances: UserBalanceDetail[];
  suggested_transfers: SuggestedTransfer[];
  recent_transfers: SettlementTransfer[];
}

export interface CreateTransferRequest {
  from_user_id: string;
  to_user_id: string;
  amount: number;
  payment_method?: string;
  tx_id?: string;
  notes?: string;
  transferred_at?: string;
}

export interface UpdateUserSplitConfigRequest {
  pix_key: string;
  pix_key_type: 'CPF' | 'EMAIL' | 'PHONE' | 'EVP';
  pix_city: string;
  split_weight: number;
}

