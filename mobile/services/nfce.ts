export function validateFiscalKeyCheckDigit(key: string): boolean {
  const clean = key.replace(/\D/g, '');
  if (clean.length !== 44) return false;
  if (/^(\d)\1{43}$/.test(clean)) return false;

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

  // Sequência direta de 44 dígitos
  const directMatch = trimmed.match(/\b\d{44}\b/);
  if (directMatch && validateFiscalKeyCheckDigit(directMatch[0])) {
    return directMatch[0];
  }

  // Tenta extrair de URL com p= ou chNFe=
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

  // Busca qualquer grupo de 44 dígitos dentro do texto
  const any44 = trimmed.replace(/\D/g, '').match(/\d{44}/);
  if (any44 && validateFiscalKeyCheckDigit(any44[0])) {
    return any44[0];
  }

  return null;
}
