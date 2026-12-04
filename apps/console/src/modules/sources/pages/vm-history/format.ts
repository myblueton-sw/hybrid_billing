const decimal = /^(-?)(\d+)(?:\.(\d+))?$/;

export function shiftDecimal(value: string, places: number): string {
  const m = decimal.exec(value);
  if (!m || places < 0) return "";
  const [, sign, whole, fraction = ""] = m;
  const digits = (whole + fraction).padStart(places + fraction.length + 1, "0");
  const point = digits.length - places - fraction.length;
  const head = digits.slice(0, point).replace(/^0+(?=\d)/, "");
  const tail = digits.slice(point).replace(/0+$/, "");
  const text = tail ? head + "." + tail : head;
  return /^0(\.0*)?$/.test(text) ? text : sign + text;
}

export function grouped(value: string): string {
  const m = decimal.exec(value);
  if (!m) return "";
  const [, sign, whole, fraction] = m;
  const head = whole.replace(/^0+(?=\d)/, "").replace(/\B(?=(\d{3})+(?!\d))/g, ",");
  return sign + head + (fraction ? "." + fraction : "");
}

export const megajoulesOfMicro = (microjoules: string) => grouped(shiftDecimal(microjoules, 12));
export const megajoulesOfJoules = (joules: string) => grouped(shiftDecimal(joules, 6));

export function seconds(n: number): string {
  return Number.isSafeInteger(n) ? grouped(String(n)) : "";
}

export function hoursMinutes(n: number): string {
  if (!Number.isSafeInteger(n) || n < 0) return "";
  const h = Math.floor(n / 3600), m = Math.floor((n % 3600) / 60), s = n % 60;
  return `${grouped(String(h))} h ${m} min` + (s ? ` ${s} s` : "");
}

export function previousUTCDay(now: Date): { from: string; to: string } {
  const to = Date.UTC(now.getUTCFullYear(), now.getUTCMonth(), now.getUTCDate());
  const iso = (ms: number) => new Date(ms).toISOString().replace(".000Z", "Z");
  return { from: iso(to - 86_400_000), to: iso(to) };
}

const tags = { en: "en-US", ko: "ko-KR", ar: "ar-u-nu-latn" } as const;

export function stampText(l: keyof typeof tags, at: string): string {
  const d = new Date(at);
  if (!at || Number.isNaN(d.getTime())) return at;
  return new Intl.DateTimeFormat(tags[l], { dateStyle: "medium", timeStyle: "short", timeZone: "UTC" }).format(d) + " UTC";
}

const utcStamp = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z$/;

export function validPeriod(from: string, to: string): boolean {
  if (!utcStamp.test(from) || !utcStamp.test(to)) return false;
  const a = Date.parse(from), b = Date.parse(to);
  return !Number.isNaN(a) && !Number.isNaN(b) && new Date(a).toISOString().replace(".000Z", "Z") === from && new Date(b).toISOString().replace(".000Z", "Z") === to && a < b;
}
