import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { generateQRCodeSVG } from '../qrcode';

describe('qrcode.ts (geração de SVG Pix ISO/IEC 18004)', () => {
  it('gera SVG válido para payload Pix BR Code', () => {
    const samplePix = '00020126330014BR.GOV.BCB.PIX0111123456789005204000053039865802BR5910TESTE USER6009SAO PAULO62070503***6304ABCD';
    const svg = generateQRCodeSVG(samplePix);
    assert.ok(svg.startsWith('<svg'));
    assert.ok(svg.includes('</svg>'));
    assert.ok(svg.includes('<path'));
  });

  it('retorna string vazia quando o texto é vazio', () => {
    assert.equal(generateQRCodeSVG(''), '');
    assert.equal(generateQRCodeSVG('   '), '');
  });
});
