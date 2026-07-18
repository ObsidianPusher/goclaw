class MemoryStorage implements Storage {
  private data = new Map<string, string>();

  get length(): number {
    return this.data.size;
  }

  clear(): void {
    this.data.clear();
  }

  getItem(key: string): string | null {
    return this.data.get(key) ?? null;
  }

  key(index: number): string | null {
    return Array.from(this.data.keys())[index] ?? null;
  }

  removeItem(key: string): void {
    this.data.delete(key);
  }

  setItem(key: string, value: string): void {
    this.data.set(key, String(value));
  }
}

function ensureStorage(name: "localStorage" | "sessionStorage"): void {
  try {
    const existing = window[name];
    if (existing) return;
  } catch {
    // Fall through and replace inaccessible storage with an in-memory shim.
  }

  Object.defineProperty(window, name, {
    configurable: true,
    value: new MemoryStorage(),
  });
}

ensureStorage("localStorage");
ensureStorage("sessionStorage");
