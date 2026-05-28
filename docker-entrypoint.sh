#!/bin/sh
set -e

# Set up writable runtime directories for agent-installed packages.
# Rootfs is read-only; /app/data is a writable Docker volume.
RUNTIME_DIR="/app/data/.runtime"
# Non-fatal: on first start with a fresh volume the directory may not be
# writable yet (volume initialisation race on some Docker runtimes).
# The app starts fine without .runtime; package installs will fail gracefully.
mkdir -p "$RUNTIME_DIR/pip" "$RUNTIME_DIR/npm-global/lib" "$RUNTIME_DIR/pip-cache" "$RUNTIME_DIR/bin" || true

# Fix .runtime ownership for app-managed plugin installs.
if [ "$(id -u)" = "0" ] && [ -d "$RUNTIME_DIR" ]; then
  chown goclaw:goclaw "$RUNTIME_DIR" 2>/dev/null || true
  chmod 0750 "$RUNTIME_DIR" 2>/dev/null || true
  chown -R goclaw:goclaw "$RUNTIME_DIR/pip" "$RUNTIME_DIR/npm-global" "$RUNTIME_DIR/pip-cache" "$RUNTIME_DIR/bin" 2>/dev/null || true
fi

# Create runtime shims for built-in executables so agent commands resolve via
# the writable runtime/bin directory instead of relying on a globally modified
# container PATH.
mkdir -p "$RUNTIME_DIR/bin" || true
if command -v pip3 >/dev/null 2>&1; then
  ln -sf "$(command -v pip3)" "$RUNTIME_DIR/bin/pip3" 2>/dev/null || true
  ln -sf "$(command -v pip3)" "$RUNTIME_DIR/bin/pip" 2>/dev/null || true
elif command -v python3 >/dev/null 2>&1; then
  cat >"$RUNTIME_DIR/bin/pip" <<'EOF'
#!/bin/sh
exec python3 -m pip "$@"
EOF
  chmod +x "$RUNTIME_DIR/bin/pip" 2>/dev/null || true
  ln -sf "$RUNTIME_DIR/bin/pip" "$RUNTIME_DIR/bin/pip3" 2>/dev/null || true
fi
if command -v python3 >/dev/null 2>&1; then
  ln -sf "$(command -v python3)" "$RUNTIME_DIR/bin/python3" 2>/dev/null || true
fi
if command -v node >/dev/null 2>&1; then
  ln -sf "$(command -v node)" "$RUNTIME_DIR/bin/node" 2>/dev/null || true
fi
if command -v npm >/dev/null 2>&1; then
  ln -sf "$(command -v npm)" "$RUNTIME_DIR/bin/npm" 2>/dev/null || true
fi
if command -v npx >/dev/null 2>&1; then
  ln -sf "$(command -v npx)" "$RUNTIME_DIR/bin/npx" 2>/dev/null || true
fi

# Fix workspace directory ownership: handle dirs created by root in previous
# container lifecycle or via manual docker exec.
# Security: -type d = real directories only (not symlinks).
# find default -P mode = never follow symlinks. -maxdepth 5 limits traversal.
if [ "$(id -u)" = "0" ] && [ -d /app/workspace ]; then
  find /app/workspace -maxdepth 5 -type d -not -user goclaw \
    -exec chown goclaw:goclaw {} + 2>/dev/null || true
fi

# Copy Claude CLI credentials from root-owned read-only mount to goclaw-accessible location.
# /app/.claude is a symlink → /app/data/.claude (writable volume, see Dockerfile).
# Uses su-exec to copy as goclaw user because sandbox overlay's cap_add override
# may remove CHOWN needed by install(1). umask 077 ensures file is created with 600.
if [ -f /app/.claude-host/.credentials.json ]; then
  (mkdir -p /app/data/.claude \
    && if command -v su-exec >/dev/null 2>&1 && [ "$(id -u)" = "0" ]; then
         su-exec goclaw sh -c 'umask 077 && cp /app/.claude-host/.credentials.json /app/data/.claude/.credentials.json'
       else
         ( umask 077 && cp /app/.claude-host/.credentials.json /app/data/.claude/.credentials.json )
       fi \
    && echo "Claude CLI credentials synced from host.") || echo "WARNING: Claude credentials copy failed (non-fatal)"
fi

# Warn if Claude credentials are mounted but CLI binary is missing (forgot --build).
if [ -d /app/.claude-host ] && ! command -v claude >/dev/null 2>&1; then
  echo "WARNING: Claude credentials mounted but claude CLI not installed. Rebuild with: --build"
fi

# Runtime paths are intentionally not exported globally. Tool execution injects
# its own PATH and package env vars so the container's default environment
# remains stable and predictable.

# Run command with privilege drop (su-exec in Docker, direct otherwise).
run_as_goclaw() {
  if command -v su-exec >/dev/null 2>&1 && [ "$(id -u)" = "0" ]; then
    exec su-exec goclaw "$@"
  else
    exec "$@"
  fi
}

case "${1:-serve}" in
  serve)
    # Auto-upgrade (schema migrations + data hooks) before starting.
    if [ -n "$GOCLAW_POSTGRES_DSN" ]; then
      echo "Running database upgrade..."
      if command -v su-exec >/dev/null 2>&1 && [ "$(id -u)" = "0" ]; then
        su-exec goclaw /app/goclaw upgrade || \
          echo "Upgrade warning (may already be up-to-date)"
      else
        /app/goclaw upgrade || \
          echo "Upgrade warning (may already be up-to-date)"
      fi
    fi
    run_as_goclaw /app/goclaw
    ;;
  upgrade)
    shift
    run_as_goclaw /app/goclaw upgrade "$@"
    ;;
  migrate)
    shift
    run_as_goclaw /app/goclaw migrate "$@"
    ;;
  onboard)
    run_as_goclaw /app/goclaw onboard
    ;;
  version)
    run_as_goclaw /app/goclaw version
    ;;
  *)
    run_as_goclaw /app/goclaw "$@"
    ;;
esac
