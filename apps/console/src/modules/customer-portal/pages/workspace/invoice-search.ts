function comparable(value: string) {
  return value.trim().toLowerCase().replace(/[٠-٩۰-۹]/g, digit => String(digit.charCodeAt(0) & 15));
}

export function matchesInvoice(invoice: {Number: string; Period: string}, query: string) {
  const text = comparable(query);
  return !text || comparable(invoice.Number).includes(text) || comparable(invoice.Period).includes(text);
}
