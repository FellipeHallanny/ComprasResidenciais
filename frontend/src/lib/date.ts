const DATE_ONLY_REGEX = /^(\d{4})-(\d{2})-(\d{2})$/;

function pad2(n: number): string {
  return String(n).padStart(2, '0');
}

/**
 * Identifica timestamps salvos exatamente à meia-noite UTC (00:00:00.000Z),
 * independentemente do offset em que o backend os serializou
 * (ex.: "2026-12-02T00:00:00Z" ou "2026-12-01T21:00:00-03:00").
 * Isso ocorre em registros legados gerados por `new Date("YYYY-MM-DD").toISOString()`
 * ou por parsers date-only no backend (ex.: Gemini OCR).
 */
export function isUtcMidnight(date: Date): boolean {
  return (
    date.getUTCHours() === 0 &&
    date.getUTCMinutes() === 0 &&
    date.getUTCSeconds() === 0 &&
    date.getUTCMilliseconds() === 0
  );
}

/**
 * Retorna a data local de hoje no formato YYYY-MM-DD (próprio para <input type="date">).
 */
export function getTodayDateInput(): string {
  const now = new Date();
  return `${now.getFullYear()}-${pad2(now.getMonth() + 1)}-${pad2(now.getDate())}`;
}

/**
 * Converte uma string ISO (ou YYYY-MM-DD) para o valor YYYY-MM-DD esperado por <input type="date">.
 * - Strings date-only (YYYY-MM-DD) são retornadas sem alteração.
 * - Timestamps legados em meia-noite UTC preservam o dia UTC para evitar recuo de -1 dia em BRT.
 * - Timestamps com horário real usam o fuso horário local do navegador.
 */
export function toDateInputValue(iso?: string | null): string {
  if (!iso) return getTodayDateInput();

  const trimmed = iso.trim();
  if (DATE_ONLY_REGEX.test(trimmed)) {
    return trimmed;
  }

  const d = new Date(trimmed);
  if (Number.isNaN(d.getTime())) {
    return getTodayDateInput();
  }

  if (isUtcMidnight(d)) {
    return `${d.getUTCFullYear()}-${pad2(d.getUTCMonth() + 1)}-${pad2(d.getUTCDate())}`;
  }

  return `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())}`;
}

/**
 * Converte o valor YYYY-MM-DD de <input type="date"> para ISO 8601 seguro para persistência em TIMESTAMPTZ.
 * - Se `originalIso` for informado, tiver horário real (não meia-noite UTC) e a data selecionada
 *   for igual à data original, preserva `originalIso` (mantendo a hora exata do cupom/Telegram).
 * - Caso contrário, fixa o horário em 12:00:00 no fuso local (meio-dia local), evitando virada
 *   de dia em qualquer fuso horário entre UTC-11 e UTC+11 e em queries SQL em UTC.
 */
export function dateInputToIso(dateInput: string, originalIso?: string | null): string {
  const trimmed = (dateInput || '').trim();

  if (originalIso) {
    const origTrimmed = originalIso.trim();
    const origDate = new Date(origTrimmed);
    if (
      !Number.isNaN(origDate.getTime()) &&
      !DATE_ONLY_REGEX.test(origTrimmed) &&
      !isUtcMidnight(origDate) &&
      toDateInputValue(origTrimmed) === trimmed
    ) {
      return origTrimmed;
    }
  }

  const match = DATE_ONLY_REGEX.exec(trimmed);
  if (match) {
    const year = Number(match[1]);
    const month = Number(match[2]);
    const day = Number(match[3]);
    return new Date(year, month - 1, day, 12, 0, 0, 0).toISOString();
  }

  const fallback = new Date(trimmed);
  if (!Number.isNaN(fallback.getTime())) {
    return fallback.toISOString();
  }

  return new Date().toISOString();
}

/**
 * Formata uma data ISO (ou YYYY-MM-DD) em pt-BR consistente com `toDateInputValue`.
 * - Para strings YYYY-MM-DD ou timestamps legados em meia-noite UTC, formata em UTC
 *   (evitando recuo de -1 dia no Brasil).
 * - Para timestamps com horário real, formata no fuso local do navegador.
 */
export function formatDateBR(
  iso?: string | null,
  options?: Intl.DateTimeFormatOptions,
  fallback?: string
): string {
  if (!iso) return fallback ?? '';

  const trimmed = iso.trim();
  const dateOnlyMatch = DATE_ONLY_REGEX.exec(trimmed);
  if (dateOnlyMatch) {
    const year = Number(dateOnlyMatch[1]);
    const month = Number(dateOnlyMatch[2]);
    const day = Number(dateOnlyMatch[3]);
    const utcDate = new Date(Date.UTC(year, month - 1, day));
    return utcDate.toLocaleDateString('pt-BR', { ...options, timeZone: 'UTC' });
  }

  const d = new Date(trimmed);
  if (Number.isNaN(d.getTime())) {
    return fallback !== undefined ? fallback : iso;
  }

  if (isUtcMidnight(d)) {
    return d.toLocaleDateString('pt-BR', { ...options, timeZone: 'UTC' });
  }

  return d.toLocaleDateString('pt-BR', options);
}
