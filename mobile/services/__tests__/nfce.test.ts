import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { validateFiscalKeyCheckDigit, extractFiscalKey } from '../nfce';

function makeValidKey(base43: string): string {
  let sum = 0;
  let weight = 2;
  for (let i = base43.length - 1; i >= 0; i--) {
    sum += parseInt(base43[i], 10) * weight;
    weight = weight >= 9 ? 2 : weight + 1;
  }
  const mod = sum % 11;
  const dv = mod === 0 || mod === 1 ? 0 : 11 - mod;
  return `${base43}${dv}`;
}

describe('NFC-e fiscal key validation & extraction', () => {
  const validSP = makeValidKey('3524014750841100015665001000000001100000001');

  it('aceita chave SP válida com dígito verificador módulo 11 correto', () => {
    assert.equal(validateFiscalKeyCheckDigit(validSP), true);
  });

  it('rejeita chave com dígito verificador alterado', () => {
    const wrongDv = (Number(validSP[43]) + 1) % 10;
    const tampered = `${validSP.slice(0, 43)}${wrongDv}`;
    assert.equal(validateFiscalKeyCheckDigit(tampered), false);
  });

  it('rejeita código de UF fora da tabela IBGE mesmo com DV válido', () => {
    const invalidUF = makeValidKey('9924014750841100015665001000000001100000001');
    assert.equal(validateFiscalKeyCheckDigit(invalidUF), false);
  });

  it('rejeita mês fora de 01..12 e sequências triviais', () => {
    const invalidMonth = makeValidKey('3524134750841100015665001000000001100000001');
    assert.equal(validateFiscalKeyCheckDigit(invalidMonth), false);
    assert.equal(validateFiscalKeyCheckDigit('0'.repeat(44)), false);
  });

  it('extrai chave de URL SEFAZ padrão (p= e chNFe=)', () => {
    assert.equal(
      extractFiscalKey(`https://www.nfce.fazenda.sp.gov.br/qrcode?p=${validSP}|2|1|1|ABC123`),
      validSP
    );
    assert.equal(
      extractFiscalKey(`https://sefaz.gov.br/consulta?chNFe=${validSP}`),
      validSP
    );
  });

  it('extrai chave em URL fora do padrão com dígitos antes e depois (janela deslizante)', () => {
    const messyUrl = `https://sefaz.local:8443/v2/consulta?id=12345&raw=${validSP}9876`;
    assert.equal(extractFiscalKey(messyUrl), validSP);
  });
});
