#!/usr/bin/env bash

set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
OUT_DIR="${OUT_DIR:-${ROOT_DIR}/dist/linux-musl-sqlite}"
CACHE_DIR="${CACHE_DIR:-${ROOT_DIR}/.tmp-cache/package-linux-musl-sqlite}"
VERSION="${VERSION:-}"
ARCHES=()
SKIP_WEB=0

usage() {
  cat <<'EOF'
用法:
  scripts/package-linux-musl-sqlite.sh [--arch arm64] [--version v1.2.3] [--skip-web]

说明:
  生成仅面向 linux + musl + sqliteonly 的单文件二进制。
  当前只支持 arm64，并内嵌 ui/web 前端。
  产物不附带运行时 bundle，执行时直接使用系统 PATH 中的 python3，
  同时保留 GitHub 二进制安装目录。
EOF
}

bootstrap_local_node() {
  local os arch node_cache_dir node_version archive_base archive_path extract_dir candidate

  os="$(uname -s | tr '[:upper:]' '[:lower:]')"
  arch="$(uname -m)"
  case "${arch}" in
    x86_64) arch="x64" ;;
    arm64|aarch64) arch="arm64" ;;
    *)
      echo "当前架构 ${arch} 不支持自动下载 Node.js，请手工安装 Node.js 22.12+ 或 20.19+。" >&2
      exit 1
      ;;
  esac
  case "${os}" in
    darwin|linux) ;;
    *)
      echo "当前系统 ${os} 不支持自动下载 Node.js，请手工安装 Node.js 22.12+ 或 20.19+。" >&2
      exit 1
      ;;
  esac

  node_version="22.12.0"
  node_cache_dir="${CACHE_DIR}/node-runtime"
  archive_base="node-v${node_version}-${os}-${arch}"
  archive_path="${node_cache_dir}/${archive_base}.tar.gz"
  extract_dir="${node_cache_dir}/${archive_base}"
  candidate="${extract_dir}/bin/node"

  if [[ ! -x "${candidate}" ]]; then
    mkdir -p "${node_cache_dir}"
    if [[ ! -f "${archive_path}" ]]; then
      echo "==> 自动下载本地 Node.js v${node_version}" >&2
      curl -fsSL "https://nodejs.org/dist/v${node_version}/${archive_base}.tar.gz" -o "${archive_path}"
    fi
    rm -rf "${extract_dir}"
    tar -xzf "${archive_path}" -C "${node_cache_dir}"
  fi

  if [[ ! -x "${candidate}" ]]; then
    echo "自动准备本地 Node.js 失败: ${candidate}" >&2
    exit 1
  fi

  echo "${candidate}"
}

require_node_for_web_build() {
  local resolved_node raw major minor

  resolved_node="$(command -v node 2>/dev/null || true)"
  for candidate in \
    "/opt/homebrew/opt/node@22/bin/node" \
    "/opt/homebrew/bin/node" \
    "/usr/local/opt/node@22/bin/node"; do
    if [[ -x "${candidate}" ]]; then
      resolved_node="${candidate}"
      break
    fi
  done

  if [[ -z "${resolved_node}" ]]; then
    resolved_node="$(bootstrap_local_node)"
  fi

  raw="$("${resolved_node}" -p 'process.versions.node' 2>/dev/null || true)"
  major="${raw%%.*}"
  minor="$(echo "${raw}" | cut -d. -f2)"
  if [[ -z "${major}" || -z "${minor}" ]]; then
    echo "无法识别 Node.js 版本: ${raw}" >&2
    exit 1
  fi

  if (( major < 20 )) || { (( major == 20 )) && (( minor < 19 )); }; then
    resolved_node="$(bootstrap_local_node)"
    raw="$("${resolved_node}" -p 'process.versions.node' 2>/dev/null || true)"
    major="${raw%%.*}"
    minor="$(echo "${raw}" | cut -d. -f2)"
  fi

  if (( major < 20 )) || { (( major == 20 )) && (( minor < 19 )); }; then
    echo "当前 Node.js 版本为 ${raw}，且自动准备本地 Node.js 失败。请安装 Node.js 22.12+ 或 20.19+。" >&2
    exit 1
  fi

  export NODE_BIN="${resolved_node}"
  export PATH="$(dirname "${resolved_node}"):${PATH}"
}

rolldown_binding_package() {
  local os arch

  os="$(uname -s | tr '[:upper:]' '[:lower:]')"
  arch="$(uname -m)"

  case "${os}/${arch}" in
    darwin/arm64) echo "@rolldown/binding-darwin-arm64" ;;
    darwin/x86_64) echo "@rolldown/binding-darwin-x64" ;;
    linux/x86_64) echo "@rolldown/binding-linux-x64-musl" ;;
    linux/arm64|linux/aarch64) echo "@rolldown/binding-linux-arm64-musl" ;;
    *)
      return 1
      ;;
  esac
}

node_resolve_from_manifest() {
  local manifest_path module_path

  manifest_path="$1"
  module_path="$2"

  "${NODE_BIN}" - <<'NODE' "${manifest_path}" "${module_path}"
const { createRequire } = require('module');
const req = createRequire(process.argv[2]);
process.stdout.write(req.resolve(process.argv[3]));
NODE
}

write_sha256_file() {
  local file_path output_path

  file_path="$1"
  output_path="$2"

  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "${file_path}" > "${output_path}"
    return 0
  fi

  if command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "${file_path}" > "${output_path}"
    return 0
  fi

  echo "未找到 sha256 校验工具，请安装 sha256sum 或 shasum。" >&2
  return 1
}

ensure_rolldown_native_binding() {
  local web_dir package_name package_version package_scope package_leaf
  local package_store_path package_link_path rolldown_manifest candidate

  web_dir="$1"
  package_name="$(rolldown_binding_package || true)"
  for candidate in "${web_dir}"/node_modules/.pnpm/rolldown@*/node_modules/rolldown/package.json; do
    if [[ -f "${candidate}" ]]; then
      rolldown_manifest="${candidate}"
      break
    fi
  done

  if [[ -z "${rolldown_manifest:-}" ]]; then
    echo "未找到 rolldown 安装目录，无法修复原生绑定。" >&2
    return 1
  fi

  if [[ -n "${package_name}" ]] && node_resolve_from_manifest "${rolldown_manifest}" "${package_name}/package.json" >/dev/null 2>&1; then
    return 0
  fi

  if [[ -z "${package_name}" ]]; then
    echo "当前平台无法自动修复 rolldown 原生绑定，请手工安装缺失的 @rolldown 绑定包。" >&2
    return 1
  fi

  package_version="$("${NODE_BIN}" - <<'NODE' "${rolldown_manifest}"
const fs = require('fs');
const { createRequire } = require('module');
const req = createRequire(process.argv[2]);
const pkgPath = req.resolve('rolldown/package.json');
const pkg = JSON.parse(fs.readFileSync(pkgPath, 'utf8'));
const dep = pkg.optionalDependencies || {};
const name = process.env.ROLLDOWN_BINDING_NAME;
process.stdout.write(dep[name] || '');
NODE
)"
  if [[ -z "${package_version}" ]]; then
    echo "无法确定 rolldown 原生绑定版本，无法继续修复。" >&2
    return 1
  fi

  package_scope="${package_name%%/*}"
  package_leaf="${package_name##*/}"
  package_store_path="${web_dir}/node_modules/.pnpm/${package_scope#@}+${package_leaf}@${package_version}/node_modules/${package_name}"
  package_link_path="$(dirname "${rolldown_manifest}")/../${package_name}"

  if [[ ! -d "${package_store_path}" ]]; then
    echo "rolldown 原生绑定缺失，且本地 store 中不存在 ${package_name}@${package_version}。" >&2
    return 1
  fi

  mkdir -p "$(dirname "${package_link_path}")"
  rm -rf "${package_link_path}"
  ln -s "${package_store_path}" "${package_link_path}"

  if ! node_resolve_from_manifest "${rolldown_manifest}" "${package_name}/package.json" >/dev/null 2>&1; then
    echo "已尝试修复 rolldown 原生绑定，但 ${package_name} 仍不可解析。" >&2
    return 1
  fi

  echo "==> 已修复 rolldown 原生绑定: ${package_name}"
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --arch)
      if [[ $# -lt 2 ]]; then
        echo "--arch 缺少参数。" >&2
        usage
        exit 1
      fi
      ARCHES+=("$2")
      shift 2
      ;;
    --version)
      if [[ $# -lt 2 ]]; then
        echo "--version 缺少参数。" >&2
        usage
        exit 1
      fi
      VERSION="$2"
      shift 2
      ;;
    --skip-web)
      SKIP_WEB=1
      shift
      ;;
    --help|-h)
      usage
      exit 0
      ;;
    *)
      echo "未知参数: $1" >&2
      usage
      exit 1
      ;;
  esac
done

if [[ ${#ARCHES[@]} -eq 0 ]]; then
  ARCHES=(arm64)
fi

for arch in "${ARCHES[@]}"; do
  case "${arch}" in
    arm64) ;;
    *)
      echo "不支持的架构: ${arch}" >&2
      exit 1
      ;;
  esac
done

if [[ -z "${VERSION}" ]] && git -C "${ROOT_DIR}" rev-parse --is-inside-work-tree >/dev/null 2>&1; then
  VERSION="$(git -C "${ROOT_DIR}" describe --tags --abbrev=0 --match 'v[0-9]*' 2>/dev/null || true)"
fi
if [[ -z "${VERSION}" ]]; then
  VERSION="dev"
fi

VERSION_NO_V="${VERSION#v}"
WEB_DIST_DIR="${ROOT_DIR}/internal/webui/dist"

mkdir -p "${OUT_DIR}" "${CACHE_DIR}"

echo "==> 清理之前的构建产物"
rm -rf "${OUT_DIR}"/*
rm -rf "${WEB_DIST_DIR}"
rm -rf "${ROOT_DIR}/ui/web/dist"
rm -rf "${ROOT_DIR}/ui/web/node_modules"
find "${ROOT_DIR}/ui/web" -name "*.tsbuildinfo" -delete 2>/dev/null || true

if [[ "${SKIP_WEB}" -ne 1 ]]; then
  require_node_for_web_build
  echo "==> 构建前端 ui/web"
  (
    cd "${ROOT_DIR}/ui/web"
    export COREPACK_HOME="${CACHE_DIR}/corepack"
    export PNPM_HOME="${CACHE_DIR}/pnpm-home"
    export npm_config_registry="https://registry.npmjs.org/"
    mkdir -p "${COREPACK_HOME}" "${PNPM_HOME}"
    corepack enable >/dev/null 2>&1 || true
    corepack prepare pnpm@10.30.1 --activate
    pnpm install --frozen-lockfile
    export ROLLDOWN_BINDING_NAME="$(rolldown_binding_package || true)"
    ensure_rolldown_native_binding "${ROOT_DIR}/ui/web"
    pnpm build
  )
  rm -rf "${WEB_DIST_DIR}"
  mkdir -p "${WEB_DIST_DIR}"
  cp -R "${ROOT_DIR}/ui/web/dist/." "${WEB_DIST_DIR}/"
elif [[ ! -d "${WEB_DIST_DIR}" ]]; then
  echo "--skip-web 已指定，但 ${WEB_DIST_DIR} 不存在。请先构建前端或去掉 --skip-web。" >&2
  exit 1
fi

LDFLAGS="-s -w -buildid= -X github.com/nextlevelbuilder/goclaw/cmd.Version=${VERSION}"

for arch in "${ARCHES[@]}"; do
  binary_path="${OUT_DIR}/goclaw-${VERSION_NO_V}-linux-musl-${arch}"

  echo "==> 构建 $(basename "${binary_path}") (arch=${arch})"
  (
    cd "${ROOT_DIR}"
    CGO_ENABLED=0 GOOS=linux GOARCH="${arch}" \
      go build -trimpath -tags "sqliteonly,embedui" -ldflags "${LDFLAGS}" \
      -o "${binary_path}" .
  )

  chmod +x "${binary_path}"
  write_sha256_file "${binary_path}" "${binary_path}.sha256"
done

echo "==> 完成"
echo "输出目录: ${OUT_DIR}"
