import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { formatBRL, formatDateBR, toDateInputValue, dateInputToIso, normalizeSearchText } from '../format';

describe('format.ts (BRL e datas consistentes com o frontend)', () => {
  it('formata valores em reais no padrão brasileiro com vírgula', () => {
    assert.match(formatBRL(12.5), /12,50/);
    assert.match(formatBRL(undefined), /0,00/);
  });

  it('preserva o dia em timestamps meia-noite UTC sem recuar para o dia anterior em BRT', () => {
    assert.equal(formatDateBR('2026-12-02T00:00:00Z'), '02/12/2026');
    assert.equal(formatDateBR('2026-12-02'), '02/12/2026');
    assert.equal(toDateInputValue('2026-12-02T00:00:00Z'), '2026-12-02');
  });

  it('retorna fallback quando a data é ausente ou inválida', () => {
    assert.equal(formatDateBR(undefined, undefined, 'N/A'), 'N/A');
    assert.equal(formatDateBR('data-invalida', undefined, 'N/A'), 'N/A');
  });

  it('converte data YYYY-MM-DD para ISO ao meio-dia local evitando virada de dia', () => {
    const iso = dateInputToIso('2026-12-02');
    assert.equal(toDateInputValue(iso), '2026-12-02');
  });

  it('normaliza busca removendo acentos e caixa alta', () => {
    assert.equal(normalizeSearchText('CAFÉ AÇÚCAR Pão'), 'cafe acucar pao');
    assert.equal(normalizeSearchText(undefined), '');
  });
});
