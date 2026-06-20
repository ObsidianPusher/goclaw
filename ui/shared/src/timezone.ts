export type TimezoneOption = { value: string; label: string };

/** "auto" = browser's local timezone. */
export const TIMEZONE_OPTIONS = [
  { value: "auto", label: "Auto (Local)" },
  { value: "UTC", label: "UTC" },
  { value: "America/New_York", label: "New York (ET)" },
  { value: "America/Chicago", label: "Chicago (CT)" },
  { value: "America/Los_Angeles", label: "Los Angeles (PT)" },
  { value: "Europe/London", label: "London (GMT/BST)" },
  { value: "Europe/Paris", label: "Paris (CET)" },
  { value: "Asia/Tokyo", label: "Tokyo (JST)" },
  { value: "Asia/Shanghai", label: "Shanghai (CST)" },
  { value: "Asia/Ho_Chi_Minh", label: "Ho Chi Minh (ICT)" },
  { value: "Asia/Singapore", label: "Singapore (SGT)" },
  { value: "Australia/Sydney", label: "Sydney (AEST)" },
] as const satisfies readonly TimezoneOption[];

/** Minimal fallback when Intl.supportedValuesOf is unavailable. */
export const FALLBACK_TIMEZONES: string[] = [
  "UTC",
  "America/New_York",
  "America/Chicago",
  "America/Denver",
  "America/Los_Angeles",
  "America/Halifax",
  "America/Sao_Paulo",
  "Europe/London",
  "Europe/Paris",
  "Europe/Berlin",
  "Europe/Moscow",
  "Asia/Dubai",
  "Asia/Kolkata",
  "Asia/Bangkok",
  "Asia/Ho_Chi_Minh",
  "Asia/Shanghai",
  "Asia/Tokyo",
  "Asia/Seoul",
  "Asia/Singapore",
  "Australia/Sydney",
  "Pacific/Auckland",
] as const;

function formatUtcOffset(tz: string): string {
  const parts = new Intl.DateTimeFormat("en-US", {
    timeZone: tz,
    timeZoneName: "shortOffset",
  }).formatToParts(new Date());
  const raw = parts.find((part) => part.type === "timeZoneName")?.value ?? "GMT";
  return raw.replace("GMT", "UTC").replace(/^UTC$/, "UTC+0");
}

function parseOffsetMinutes(offset: string): number {
  const match = offset.match(/UTC([+-]?)(\d+)(?::(\d+))?/);
  if (!match) return 0;

  const sign = match[1] === "-" ? -1 : 1;
  return sign * (parseInt(match[2] ?? "0", 10) * 60 + parseInt(match[3] ?? "0", 10));
}

function getIntlSupportedTimezones(): string[] | null {
  const intlWithSupportedValues = Intl as typeof globalThis.Intl & {
    supportedValuesOf?: (key: "timeZone") => string[];
  };

  if (typeof intlWithSupportedValues.supportedValuesOf !== "function") {
    return null;
  }

  return intlWithSupportedValues.supportedValuesOf("timeZone");
}

/** Resolve to canonical IANA name (drops deprecated aliases like Asia/Saigon → Asia/Ho_Chi_Minh). */
function canonicalizeTimezone(tz: string): string | null {
  try {
    return new Intl.DateTimeFormat("en-US", { timeZone: tz }).resolvedOptions().timeZone;
  } catch {
    return null;
  }
}

let cachedTimezones: TimezoneOption[] | undefined;
let cachedTimezoneSet: Set<string> | undefined;

/** All IANA timezones with dynamic UTC offsets, sorted by offset then name. */
export function getAllIanaTimezones(): TimezoneOption[] {
  if (cachedTimezones) return cachedTimezones;

  const supported = getIntlSupportedTimezones();
  const timezoneNames = supported ? [...supported] : [...FALLBACK_TIMEZONES];

  if (!timezoneNames.includes("UTC")) timezoneNames.unshift("UTC");

  const canonical = new Set<string>();
  for (const timezone of timezoneNames) {
    const canonicalTimezone = canonicalizeTimezone(timezone);
    if (canonicalTimezone) canonical.add(canonicalTimezone);
  }

  const entries = Array.from(canonical).map((timezone) => {
    const offset = formatUtcOffset(timezone);
    return {
      value: timezone,
      label: `${timezone} (${offset})`,
      offsetMinutes: parseOffsetMinutes(offset),
    };
  });

  entries.sort((left, right) => {
    if (left.offsetMinutes !== right.offsetMinutes) {
      return left.offsetMinutes - right.offsetMinutes;
    }
    return left.value.localeCompare(right.value);
  });

  cachedTimezones = entries.map(({ value, label }) => ({ value, label }));
  return cachedTimezones;
}

/** Check if a value is a valid IANA timezone from the dynamic list. */
export function isValidIanaTimezone(tz: string): boolean {
  if (!cachedTimezoneSet) {
    cachedTimezoneSet = new Set(getAllIanaTimezones().map((timezone) => timezone.value));
  }
  return cachedTimezoneSet.has(tz);
}

/** Desktop-friendly plain string list. */
export function getAllTimezones(): string[] {
  return getAllIanaTimezones().map((timezone) => timezone.value);
}
