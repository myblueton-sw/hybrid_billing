const mebibyte = 1048576n;
const grouped = (n: bigint) => n.toLocaleString("en-US");

export function mib(bytes: number): string {
  const b = BigInt(bytes);
  if (b % mebibyte === 0n) return grouped(b / mebibyte);
  const hundredths = (b * 100n + mebibyte / 2n) / mebibyte;
  if (hundredths === 0n) return "< 0.01";
  return grouped(hundredths / 100n) + "." + String(hundredths % 100n).padStart(2, "0");
}

export const bytesText = (bytes: number) => grouped(BigInt(bytes));

export function basisPoints(bp: number): string {
  const text = String(bp).padStart(3, "0");
  return text.slice(0, -2) + "." + text.slice(-2);
}
