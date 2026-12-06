const DATE_ONLY_REGEX = /^(\d{4})-(\d{2})-(\d{2})$/;

const brlFormatter = new Intl.NumberFormat('pt-BR', {
  style: 'currency',
  currency: 'BRL',
});

export function formatBRL(val: number | undefined | null): string {
  return brlFormatter.format(val ?? 0);
}

export function normalizeSearchText(value?: string | null): string {
  return (value ?? '').normalize('NFD').replace(/[\u0300-\u036f]/g, '').toLowerCase();
}

function pad2(n: number): string {
  return String(n).padStart(2, '0');
}

/**
 * Identifica timestamps salvos exatamente à meia-noite UTC (00:00:00.000Z).
 * Ocorre em registros legados ou parsers date-only (ex.: Gemini OCR), evitando
 * recuo de -1 dia ao formatar em BRT (UTC-3).
 */
export function isUtcMidnight(date: Date): boolean {
  return (
    date.getUTCHours() === 0 &&
    date.getUTCMinutes() === 0 &&
    date.getUTCSeconds() === 0 &&
    date.getUTCMilliseconds() === 0
  );
}

export function getTodayDateInput(): string {
  const now = new Date();
  return `${now.getFullYear()}-${pad2(now.getMonth() + 1)}-${pad2(now.getDate())}`;
}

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

export function formatDateBR(
  iso?: string | null,
  options?: Intl.DateTimeFormatOptions,
  fallback = 'Data não informada'
): string {
  if (!iso) return fallback;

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
    return fallback;
  }

  if (isUtcMidnight(d)) {
    return d.toLocaleDateString('pt-BR', { ...options, timeZone: 'UTC' });
  }

  return d.toLocaleDateString('pt-BR', options);
}
