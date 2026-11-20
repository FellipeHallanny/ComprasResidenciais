// Utilitários para formatação, validação matemática e consulta automática de CNPJ (OpenCNPJ)

import type { CNPJDetails } from '../types';
import { api } from './api';

const CNPJ_WEIGHTS_FIRST = [5, 4, 3, 2, 9, 8, 7, 6, 5, 4, 3, 2];
const CNPJ_WEIGHTS_SECOND = [6, 5, 4, 3, 2, 9, 8, 7, 6, 5, 4, 3, 2];

/**
 * Remove todos os caracteres não numéricos.
 */
export function cleanCNPJ(raw: string): string {
  return (raw || '').replace(/\D/g, '');
}

/**
 * Aplica máscara de CNPJ (00.000.000/0000-00) de forma progressiva conforme digitação.
 */
export function maskCNPJInput(value: string): string {
  const digits = cleanCNPJ(value).slice(0, 14);
  if (digits.length <= 2) return digits;
  if (digits.length <= 5) return `${digits.slice(0, 2)}.${digits.slice(2)}`;
  if (digits.length <= 8) return `${digits.slice(0, 2)}.${digits.slice(2, 5)}.${digits.slice(5)}`;
  if (digits.length <= 12) return `${digits.slice(0, 2)}.${digits.slice(2, 5)}.${digits.slice(5, 8)}/${digits.slice(8)}`;
  return `${digits.slice(0, 2)}.${digits.slice(2, 5)}.${digits.slice(5, 8)}/${digits.slice(8, 12)}-${digits.slice(12, 14)}`;
}

/**
 * Formata um CNPJ numérico completo (14 dígitos) para 00.000.000/0000-00.
 */
export function formatCNPJ(value: string): string {
  const digits = cleanCNPJ(value);
  if (digits.length !== 14) return value;
  return digits.replace(/^(\d{2})(\d{3})(\d{3})(\d{4})(\d{2})$/, '$1.$2.$3/$4-$5');
}

/**
 * Formata CEP de 8 dígitos para 00000-000.
 */
export function formatCEP(value: string): string {
  const digits = (value || '').replace(/\D/g, '');
  if (digits.length !== 8) return value;
  return `${digits.slice(0, 5)}-${digits.slice(5, 8)}`;
}

/**
 * Validação dos dígitos verificadores do CNPJ pelo algoritmo oficial (módulo 11 da Receita Federal).
 */
export function validateCNPJ(value: string): boolean {
  const digits = cleanCNPJ(value);
  if (digits.length !== 14) return false;

  // Rejeita sequências conhecidas de dígitos repetidos
  if (/^(\d)\1{13}$/.test(digits)) return false;

  // Primeiro dígito verificador
  let sum = 0;
  for (let i = 0; i < 12; i++) {
    sum += Number(digits[i]) * CNPJ_WEIGHTS_FIRST[i];
  }
  const remFirst = sum % 11;
  const expectedFirst = remFirst < 2 ? 0 : 11 - remFirst;
  if (Number(digits[12]) !== expectedFirst) return false;

  // Segundo dígito verificador
  sum = 0;
  for (let i = 0; i < 13; i++) {
    sum += Number(digits[i]) * CNPJ_WEIGHTS_SECOND[i];
  }
  const remSecond = sum % 11;
  const expectedSecond = remSecond < 2 ? 0 : 11 - remSecond;
  if (Number(digits[13]) !== expectedSecond) return false;

  return true;
}

function toTitleCasePT(str: string): string {
  if (!str) return '';
  const prepositions = new Set(['de', 'da', 'do', 'das', 'dos', 'e']);
  return str
    .toLowerCase()
    .split(/\s+/)
    .map((word, idx) => {
      if (idx > 0 && prepositions.has(word)) return word;
      return word.charAt(0).toUpperCase() + word.slice(1);
    })
    .join(' ');
}

/**
 * Monta endereço legível e formatado a partir dos campos do CNPJ.
 */
export function formatAddressFromCNPJ(data: {
  tipo_logradouro?: string;
  logradouro?: string;
  numero?: string;
  complemento?: string;
  bairro?: string;
  municipio?: string;
  uf?: string;
  cep?: string;
}): string {
  const streetParts: string[] = [];
  if (data.tipo_logradouro?.trim()) streetParts.push(toTitleCasePT(data.tipo_logradouro.trim()));
  if (data.logradouro?.trim()) streetParts.push(toTitleCasePT(data.logradouro.trim()));
  const fullStreet = streetParts.join(' ');

  const parts: string[] = [];
  if (fullStreet) {
    const num = (data.numero || '').trim();
    if (num && num.toUpperCase() !== 'S/N' && num.toUpperCase() !== 'SN') {
      parts.push(`${fullStreet}, ${num}`);
    } else {
      parts.push(fullStreet);
    }
  }

  if (data.complemento?.trim()) parts.push(data.complemento.trim());
  if (data.bairro?.trim()) parts.push(toTitleCasePT(data.bairro.trim()));

  const mun = toTitleCasePT((data.municipio || '').trim());
  const uf = (data.uf || '').trim().toUpperCase();
  if (mun && uf) {
    parts.push(`${mun} - ${uf}`);
  } else if (mun) {
    parts.push(mun);
  } else if (uf) {
    parts.push(uf);
  }

  if (data.cep?.trim()) {
    parts.push(`CEP ${formatCEP(data.cep.trim())}`);
  }

  return parts.join(', ');
}

/**
 * Consulta dados cadastrais do CNPJ via API do Backend (OpenCNPJ) com fallback resiliente direto para a API pública.
 */
export async function searchCNPJ(rawCNPJ: string, signal?: AbortSignal): Promise<CNPJDetails> {
  const clean = cleanCNPJ(rawCNPJ);
  if (clean.length !== 14) {
    throw new Error('Informe um CNPJ completo com 14 dígitos numéricos.');
  }

  if (!validateCNPJ(clean)) {
    throw new Error('CNPJ inválido (dígitos verificadores incorretos).');
  }

  // 1. Tenta a rota autenticada do backend Go
  try {
    return await api.lookupCNPJ(clean, signal);
  } catch (backendErr: any) {
    // Se o backend retornou 404 explícito ou erro de validação, propaga o erro imediatamente
    const errMsg = backendErr?.message || '';
    if (errMsg.includes('não encontrado') || errMsg.includes('inválido')) {
      throw backendErr;
    }

    // Se a requisição foi abortada intencionalmente (ex: usuário digitou outro número)
    if (signal?.aborted) {
      throw backendErr;
    }

    // 2. Fallback direto para OpenCNPJ público se o backend estiver inacessível ou em falha temporária
    try {
      const res = await fetch(`https://api.opencnpj.org/${clean}`, {
        method: 'GET',
        headers: { Accept: 'application/json' },
        signal,
      });

      if (res.status === 404) {
        throw new Error(`CNPJ ${formatCNPJ(clean)} não encontrado na base pública da Receita Federal.`);
      }

      if (!res.ok) {
        throw new Error(`Falha na API pública OpenCNPJ (HTTP ${res.status}).`);
      }

      const raw = await res.json();
      const formattedAddr = formatAddressFromCNPJ({
        tipo_logradouro: raw.tipo_logradouro,
        logradouro: raw.logradouro,
        numero: raw.numero,
        complemento: raw.complemento,
        bairro: raw.bairro,
        municipio: raw.municipio,
        uf: raw.uf,
        cep: raw.cep,
      });

      let primaryPhone = '';
      if (Array.isArray(raw.telefones) && raw.telefones.length > 0) {
        const ph = raw.telefones.find((t: any) => !t.is_fax) || raw.telefones[0];
        if (ph.ddd && ph.numero) {
          primaryPhone = `(${ph.ddd}) ${ph.numero}`;
        }
      }

      const details: CNPJDetails = {
        cnpj: clean,
        formatted_cnpj: formatCNPJ(clean),
        razao_social: (raw.razao_social || '').trim(),
        nome_fantasia: (raw.nome_fantasia || '').trim(),
        situacao_cadastral: (raw.situacao_cadastral || '').trim(),
        data_situacao_cadastral: (raw.data_situacao_cadastral || '').trim(),
        matriz_filial: (raw.matriz_filial || '').trim(),
        tipo_logradouro: (raw.tipo_logradouro || '').trim(),
        logradouro: (raw.logradouro || '').trim(),
        numero: (raw.numero || '').trim(),
        complemento: (raw.complemento || '').trim(),
        bairro: (raw.bairro || '').trim(),
        cep: cleanCNPJ(raw.cep || ''),
        formatted_cep: formatCEP(raw.cep || ''),
        uf: (raw.uf || '').trim().toUpperCase(),
        municipio: (raw.municipio || '').trim(),
        formatted_address: formattedAddr,
        telefone: primaryPhone,
        email: (raw.email || '').trim().toLowerCase(),
        cnae_principal: (raw.cnae_principal || '').trim(),
      };

      return details;
    } catch (fallbackErr: any) {
      if (signal?.aborted) throw fallbackErr;
      throw new Error(fallbackErr.message || 'Não foi possível consultar os dados do CNPJ.');
    }
  }
}
