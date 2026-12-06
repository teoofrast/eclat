import type { OrderStatus } from "./api";

// Тенге обычно без дробной части: тиыны показываем, только если они есть.
const kzt = new Intl.NumberFormat("ru-KZ", { style: "currency", currency: "KZT", minimumFractionDigits: 0 });

export function formatPrice(minor: number): string {
  return kzt.format(minor / 100);
}

/** Тиыны → строка для поля ввода: 150000 → "1500", 149990 → "1499.90". */
export function minorToInput(minor: number): string {
  return minor % 100 === 0 ? String(minor / 100) : (minor / 100).toFixed(2);
}

/**
 * Разбирает цену в тенге ("1499", "1499,9", "1 499.90") в тиыны.
 * Считает по строке, без дробной арифметики. null — если ввод некорректен.
 */
export function parsePrice(input: string): number | null {
  const match = /^(\d+)(?:[.,](\d{1,2}))?$/.exec(input.replace(/\s/g, ""));
  if (!match) {
    return null;
  }
  const tiyn = (match[2] ?? "").padEnd(2, "0");
  const minor = Number(match[1]) * 100 + Number(tiyn);
  return Number.isSafeInteger(minor) ? minor : null;
}

export function formatDate(iso: string): string {
  return new Date(iso).toLocaleString("ru-RU", { dateStyle: "medium", timeStyle: "short" });
}

export const orderStatusLabels: Record<OrderStatus, string> = {
  new: "Новый",
  paid: "Оплачен",
  shipped: "Отправлен",
  completed: "Выполнен",
  cancelled: "Отменён",
};
