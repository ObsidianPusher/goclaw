export interface SessionListLike {
  key: string;
  updated: string | number | Date;
  created: string | number | Date;
  messageCount?: number;
  label?: string;
  metadata?: Record<string, string>;
}

export interface SessionGroup<T extends SessionListLike> {
  key: string;
  label: string;
  items: T[];
}

export type SessionAgeGroupKey = "today" | "yesterday" | "last7Days" | "last30Days" | "older";

export function isSessionPinned(session: SessionListLike): boolean {
  const pinned = session.metadata?.pinned;
  return pinned === "1" || pinned === "true";
}

export function getSessionDisplayTitle(session: SessionListLike, fallback: string): string {
  return session.label?.trim() || session.metadata?.chat_title?.trim() || session.metadata?.display_name?.trim() || fallback;
}

function toDate(value: string | number | Date): Date {
  return value instanceof Date ? value : new Date(value);
}

export function groupSessionAge(updated: string | number | Date, now = new Date()): SessionAgeGroupKey {
  const date = toDate(updated);
  const todayStart = new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime();
  const yesterdayStart = todayStart - 86_400_000;
  const last7DaysStart = todayStart - 6 * 86_400_000;
  const last30DaysStart = todayStart - 29 * 86_400_000;
  const time = date.getTime();

  if (time >= todayStart) return "today";
  if (time >= yesterdayStart) return "yesterday";
  if (time >= last7DaysStart) return "last7Days";
  if (time >= last30DaysStart) return "last30Days";
  return "older";
}

export function sortSessionsByPinnedAndUpdated<T extends SessionListLike>(sessions: T[]): T[] {
  return [...sessions].sort((a, b) => {
    const pinDelta = Number(isSessionPinned(b)) - Number(isSessionPinned(a));
    if (pinDelta !== 0) return pinDelta;
    const timeDelta = toDate(b.updated).getTime() - toDate(a.updated).getTime();
    if (timeDelta !== 0) return timeDelta;
    return a.key.localeCompare(b.key);
  });
}

export function groupSessionsByPinnedAndAge<T extends SessionListLike>(
  sessions: T[],
  labels: Record<SessionAgeGroupKey | "pinned", string>,
  now = new Date(),
): SessionGroup<T>[] {
  const pinned = sessions.filter(isSessionPinned);
  const rest = sessions.filter((session) => !isSessionPinned(session));
  const buckets: Record<SessionAgeGroupKey, T[]> = {
    today: [],
    yesterday: [],
    last7Days: [],
    last30Days: [],
    older: [],
  };

  for (const session of rest) {
    buckets[groupSessionAge(session.updated, now)].push(session);
  }

  const groups: SessionGroup<T>[] = [];
  if (pinned.length > 0) {
    groups.push({ key: "pinned", label: labels.pinned, items: sortSessionsByPinnedAndUpdated(pinned) });
  }

  const orderedBuckets: SessionAgeGroupKey[] = ["today", "yesterday", "last7Days", "last30Days", "older"];
  for (const bucketKey of orderedBuckets) {
    const items = sortSessionsByPinnedAndUpdated(buckets[bucketKey]);
    if (items.length > 0) {
      groups.push({ key: bucketKey, label: labels[bucketKey], items });
    }
  }

  return groups;
}

export function getSessionGroups<T extends SessionListLike>(
  sessions: T[],
  labels: Record<SessionAgeGroupKey | "pinned", string>,
  now = new Date(),
): SessionGroup<T>[] {
  return groupSessionsByPinnedAndAge(sessions, labels, now);
}
