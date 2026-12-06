export const IBGE_UF_MAP: Record<string, string> = {
  '11': 'RO', '12': 'AC', '13': 'AM', '14': 'RR', '15': 'PA', '16': 'AP', '17': 'TO',
  '21': 'MA', '22': 'PI', '23': 'CE', '24': 'RN', '25': 'PB', '26': 'PE', '27': 'AL', '28': 'SE', '29': 'BA',
  '31': 'MG', '32': 'ES', '33': 'RJ', '35': 'SP',
  '41': 'PR', '42': 'SC', '43': 'RS',
  '50': 'MS', '51': 'MT', '52': 'GO', '53': 'DF',
};

export function validateFiscalKeyCheckDigit(key: string): boolean {
  const clean = key.replace(/\D/g, '');
  if (clean.length !== 44) return false;
  if (/^(\d)\1{43}$/.test(clean)) return false;

  const ufCode = clean.substring(0, 2);
  if (!IBGE_UF_MAP[ufCode]) return false;

  const month = parseInt(clean.substring(4, 6), 10);
  if (month < 1 || month > 12) return false;

  const base = clean.slice(0, 43);
  const expectedDigit = parseInt(clean.charAt(43), 10);

  let sum = 0;
  let weight = 2;
  for (let i = base.length - 1; i >= 0; i--) {
    sum += parseInt(base[i], 10) * weight;
    weight++;
    if (weight > 9) weight = 2;
  }

  const mod = sum % 11;
  const calculatedDigit = mod === 0 || mod === 1 ? 0 : 11 - mod;
  return calculatedDigit === expectedDigit;
}

export function extractFiscalKey(text: string): string | null {
  if (!text) return null;
  const trimmed = text.trim();

  // 1. Sequência direta de 44 dígitos
  const directMatch = trimmed.match(/\b\d{44}\b/);
  if (directMatch && validateFiscalKeyCheckDigit(directMatch[0])) {
    return directMatch[0];
  }

  // 2. Tenta extrair de URL com p= ou chNFe=
  try {
    const url = new URL(trimmed);
    const pParam = url.searchParams.get('p') || url.searchParams.get('P');
    if (pParam) {
      const parts = pParam.split('|');
      for (const part of parts) {
        const cleanPart = part.replace(/\D/g, '');
        if (cleanPart.length === 44 && validateFiscalKeyCheckDigit(cleanPart)) {
          return cleanPart;
        }
      }
    }

    const chParam = url.searchParams.get('chNFe') || url.searchParams.get('chave') || url.searchParams.get('ch');
    if (chParam) {
      const cleanCh = chParam.replace(/\D/g, '');
      if (cleanCh.length === 44 && validateFiscalKeyCheckDigit(cleanCh)) {
        return cleanCh;
      }
    }
  } catch {}

  // 3. Fallback: percorre todas as janelas contíguas de 44 dígitos (igual ao frontend)
  const digits = trimmed.replace(/\D/g, '');
  if (digits.length === 44 && validateFiscalKeyCheckDigit(digits)) {
    return digits;
  }
  if (digits.length > 44) {
    for (let i = 0; i <= digits.length - 44; i++) {
      const candidate = digits.substring(i, i + 44);
      if (validateFiscalKeyCheckDigit(candidate)) {
        return candidate;
      }
    }
  }

  return null;
}
