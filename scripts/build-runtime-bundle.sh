#!/usr/bin/env bash

set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
OUT_DIR="${OUT_DIR:-${ROOT_DIR}/dist/runtime-bundle}"
PYTHON_VERSION="${RUNTIME_PYTHON_VERSION:-3.10.20}"
BUNDLE_VERSION="${RUNTIME_BUNDLE_VERSION:-v1}"
PLATFORM="${RUNTIME_PLATFORM:-linux-musl-arm64}"
PYTHON_RELEASE="${RUNTIME_PYTHON_RELEASE:-20260408}"
PYTHON_FILE="${RUNTIME_PYTHON_FILE:-cpython-${PYTHON_VERSION}+${PYTHON_RELEASE}-aarch64-unknown-linux-musl-install_only.tar.gz}"
PYTHON_DEFAULT_URLS=(
  "https://mirror.nju.edu.cn/github-release/astral-sh/python-build-standalone/${PYTHON_RELEASE}/${PYTHON_FILE}"
  "https://github.com/astral-sh/python-build-standalone/releases/download/${PYTHON_RELEASE}/${PYTHON_FILE}"
)

usage() {
  cat <<'EOF'
用法:
  scripts/build-runtime-bundle.sh [--output-dir <dir>]

说明:
  从本地档案或下载地址组装 runtime bundle 目录。
  默认会从可用镜像下载 Python standalone runtime。
  也可通过 RUNTIME_PYTHON_ARCHIVE 覆盖为本地文件。
  可选：RUNTIME_PYTHON_VERSION / RUNTIME_BUNDLE_VERSION / RUNTIME_PLATFORM
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --output-dir)
      OUT_DIR="$2"
      shift 2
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

download_or_use_archive() {
  local name archive_env url_envs_env dest_dir dest_path urls raw_urls url
  name="$1"
  archive_env="$2"
  url_envs_env="$3"
  dest_dir="$4"
  dest_path="${dest_dir}/${name}.tar.gz"

  mkdir -p "${dest_dir}"
  if [[ -n "${!archive_env:-}" ]]; then
    if [[ ! -f "${!archive_env}" ]]; then
      echo "指定的 ${name} archive 不存在: ${!archive_env}" >&2
      exit 1
    fi
    cp -f "${!archive_env}" "${dest_path}"
    return 0
  fi
  raw_urls="${!url_envs_env:-}"
  urls=()
  if [[ -n "${raw_urls}" ]]; then
    IFS='|' read -r -a urls <<< "${raw_urls}"
  else
    case "${name}" in
      python) urls=("${PYTHON_DEFAULT_URLS[@]}") ;;
    esac
  fi

  if [[ ${#urls[@]} -eq 0 ]]; then
    echo "未提供 ${name} runtime 的本地档案或下载地址。" >&2
    exit 1
  fi

  mkdir -p "${dest_dir}"
  local tmp_path
  tmp_path="${dest_path}.part"
  rm -f "${tmp_path}"
  for url in "${urls[@]}"; do
    [[ -z "${url}" ]] && continue
    echo "==> 下载 ${name} runtime: ${url}" >&2
    if curl --fail --location --retry 4 --retry-all-errors --connect-timeout 20 --speed-time 30 --speed-limit 1024 --progress-bar "${url}" -o "${tmp_path}"; then
      mv -f "${tmp_path}" "${dest_path}"
      return 0
    fi
    rm -f "${tmp_path}"
    echo "==> 下载失败，尝试备用源" >&2
  done

  echo "下载 ${name} runtime 失败，所有备用源均不可用。" >&2
  exit 1
}

extract_archive_root() {
  local archive_path target_dir tmp_dir root_dir
  archive_path="$1"
  target_dir="$2"

  tmp_dir="$(mktemp -d)"
  trap 'rm -rf "${tmp_dir}"' RETURN
  tar -xf "${archive_path}" -C "${tmp_dir}"

  mkdir -p "${target_dir}"
  root_dir="$(find "${tmp_dir}" -mindepth 1 -maxdepth 1 | head -n 1)"
  if [[ -d "${root_dir}" ]]; then
    cp -a "${root_dir}/." "${target_dir}/"
  else
    cp -a "${tmp_dir}/." "${target_dir}/"
  fi
  rm -rf "${tmp_dir}"
  trap - RETURN
}

mkdir -p "${OUT_DIR}/core"

python_archive_dir="${OUT_DIR}/_archives"

download_or_use_archive "python" "RUNTIME_PYTHON_ARCHIVE" "RUNTIME_PYTHON_URL" "${python_archive_dir}"

extract_archive_root "${python_archive_dir}/python.tar.gz" "${OUT_DIR}/core/python"

cat > "${OUT_DIR}/runtime-manifest.json" <<EOF
{"schema":"goclaw.runtime.bundle/v1","bundle_version":"${BUNDLE_VERSION}","platform":"${PLATFORM}","runtimes":[{"name":"python3","version":"${PYTHON_VERSION}","entry":"core/python/bin/python3"}],"required_files":["core/python/bin/python3"]}
EOF

echo "${OUT_DIR}"
