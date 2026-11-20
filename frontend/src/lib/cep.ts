// Utilitários para formatação, validação e consulta automática de CEP (ViaCEP)
// com arquitetura em duas camadas: backend Go autenticado como primário e fallback direto no navegador.

import type { CEPDetails } from '../types';
import { api } from './api';

/**
 * Remove todos os caracteres não numéricos do CEP.
 */
export function cleanCEP(raw: string): string {
  return (raw || '').replace(/\D/g, '');
}

/**
 * Aplica máscara de CEP (00000-000) de forma progressiva conforme digitação.
 */
export function maskCEPInput(value: string): string {
  const digits = cleanCEP(value).slice(0, 8);
  if (digits.length <= 5) return digits;
  return `${digits.slice(0, 5)}-${digits.slice(5, 8)}`;
}

/**
 * Formata um CEP numérico completo (8 dígitos) para 00000-000.
 */
export function formatCEP(value: string): string {
  const digits = cleanCEP(value);
  if (digits.length !== 8) return value;
  return `${digits.slice(0, 5)}-${digits.slice(5, 8)}`;
}

/**
 * Validação do CEP (deve conter exatamente 8 dígitos numéricos).
 */
export function validateCEP(value: string): boolean {
  const digits = cleanCEP(value);
  return digits.length === 8 && /^\d{8}$/.test(digits);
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
 * Monta endereço legível e formatado a partir dos campos do CEP.
 */
export function formatAddressFromCEP(data: {
  logradouro?: string;
  complemento?: string;
  bairro?: string;
  localidade?: string;
  uf?: string;
  cep?: string;
}): string {
  const parts: string[] = [];

  if (data.logradouro?.trim()) {
    parts.push(toTitleCasePT(data.logradouro.trim()));
  }

  if (data.complemento?.trim()) {
    parts.push(data.complemento.trim());
  }

  if (data.bairro?.trim()) {
    parts.push(toTitleCasePT(data.bairro.trim()));
  }

  const loc = toTitleCasePT((data.localidade || '').trim());
  const uf = (data.uf || '').trim().toUpperCase();
  if (loc && uf) {
    parts.push(`${loc} - ${uf}`);
  } else if (loc) {
    parts.push(loc);
  } else if (uf) {
    parts.push(uf);
  }

  if (data.cep?.trim()) {
    parts.push(`CEP ${formatCEP(data.cep.trim())}`);
  }

  return parts.join(', ');
}

/**
 * Consulta dados de endereço via API do Backend (ViaCEP) com fallback resiliente direto para a API pública.
 */
export async function searchCEP(rawCEP: string, signal?: AbortSignal): Promise<CEPDetails> {
  const clean = cleanCEP(rawCEP);
  if (clean.length !== 8) {
    throw new Error('Informe um CEP válido com 8 dígitos numéricos.');
  }

  // 1. Tenta a rota autenticada do backend Go
  try {
    return await api.lookupCEP(clean, signal);
  } catch (backendErr: any) {
    // Se o backend retornou 404 explícito ou erro de validação, propaga o erro imediatamente
    const errMsg = backendErr?.message || '';
    if (errMsg.includes('não encontrado') || errMsg.includes('inválido')) {
      throw backendErr;
    }

    // Se a requisição foi abortada intencionalmente (ex: usuário continuou digitando)
    if (signal?.aborted) {
      throw backendErr;
    }

    // 2. Fallback direto para o ViaCEP público se o backend estiver inacessível ou em falha temporária
    try {
      const res = await fetch(`https://viacep.com.br/ws/${clean}/json/`, {
        method: 'GET',
        headers: { Accept: 'application/json' },
        signal,
      });

      if (!res.ok) {
        throw new Error(`Falha ao consultar CEP (HTTP ${res.status}).`);
      }

      const raw = await res.json();
      if (raw.erro === true || raw.erro === 'true') {
        throw new Error(`CEP "${formatCEP(clean)}" não encontrado na base dos Correios.`);
      }

      const formattedAddr = formatAddressFromCEP({
        logradouro: raw.logradouro,
        complemento: raw.complemento,
        bairro: raw.bairro,
        localidade: raw.localidade,
        uf: raw.uf,
        cep: raw.cep || clean,
      });

      const details: CEPDetails = {
        cep: clean,
        formatted_cep: formatCEP(clean),
        logradouro: (raw.logradouro || '').trim(),
        complemento: (raw.complemento || '').trim(),
        bairro: (raw.bairro || '').trim(),
        localidade: (raw.localidade || '').trim(),
        uf: (raw.uf || '').trim().toUpperCase(),
        estado: (raw.estado || '').trim(),
        regiao: (raw.regiao || '').trim(),
        ibge: (raw.ibge || '').trim(),
        ddd: (raw.ddd || '').trim(),
        formatted_address: formattedAddr,
      };

      return details;
    } catch (fallbackErr: any) {
      if (signal?.aborted) throw fallbackErr;
      throw new Error(fallbackErr.message || 'Falha ao buscar CEP.');
    }
  }
}
