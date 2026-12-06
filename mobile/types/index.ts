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
  formatted_address: string;
}

export interface CEPDetails {
  cep: string;
  formatted_cep: string;
  logradouro: string;
  bairro: string;
  localidade: string;
  uf: string;
  formatted_address: string;
}

export type PurchaseStatus = 'DRAFT' | 'CONFIRMED';
export type PurchaseOrigin = 'MANUAL' | 'LLM' | 'LLM_UPLOAD' | 'SEFAZ' | 'VOICE' | 'TELEGRAM';

export interface NoPurchaseAudioResponse {
  status: string;
  message: string;
}

export type UploadReceiptResponse = Purchase | NoPurchaseAudioResponse;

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
  discount?: number;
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
  discount?: number;
  is_shared?: boolean;
  created_at: string;
  updated_at: string;
  items?: PurchaseItem[];
  user?: User;
  store?: Store;
}

export interface DeletePurchaseResponse {
  message: string;
  id: string;
}

export interface DeletePurchaseItemResponse {
  message: string;
  purchase: Purchase;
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

export interface CanonicalProduct {
  id: string;
  name: string;
  category: string;
  base_unit: string;
  created_at: string;
  updated_at: string;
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

export interface ShoppingListItem {
  id: string;
  canonical_product_id?: string;
  product_name: string;
  quantity: number;
  unit: string;
  preferred_store?: string;
  preferred_store_address?: string;
  estimated_price?: number;
  is_checked: boolean;
}
