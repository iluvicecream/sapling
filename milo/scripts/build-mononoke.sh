#!/usr/bin/env bash
set -euo pipefail

# Build Mononoke services (SLAPI, SCS, scsc, Git, LFS) for macOS and/or Linux.
# Supports native macOS builds and VM-free Linux x86_64 cross-compilation via cargo-zigbuild.

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/../.." && pwd)"
MONONOKE_MANIFEST="${REPO_ROOT}/eden/mononoke/Cargo.toml"
DIST_ROOT="${REPO_ROOT}/_dist"
CACHE_DIR="${DIST_ROOT}/.cache"

DEFAULT_BINS=(mononoke scs_server scsc git_server lfs_server)
GLIBC_VERSION="${GLIBC_VERSION:-2.31}"
OPENSSL_VERSION="${OPENSSL_VERSION:-3.4.1}"

TARGET=""
PROFILE="release"
BINS=()
SKIP_OPENSSL_BUILD=0

usage() {
	cat <<EOF
Usage: $(basename "$0") [OPTIONS] [BINARIES...]

Build Mononoke service binaries into _dist/mononoke-<platform>/.

Options:
  -t, --target <macos|linux|all>   Target platform (default: macos on macOS, linux on Linux)
  -p, --profile <release|dev>      Cargo build profile (default: release)
  -o, --out-dir <dir>              Output root directory (default: _dist)
  -h, --help                       Show this help message

Binaries (default: all 5):
  mononoke     Sapling Remote API (SLAPI) server
  scs_server   Source Control Service (Thrift) server
  scsc         Source Control Service CLI client
  git_server   Mononoke Git HTTP server
  lfs_server   Mononoke Git LFS server

Environment overrides:
  OPENSSL_LINUX_DIR   Pre-built static OpenSSL prefix for Linux x86_64 cross-compile
  GLIBC_VERSION       Target glibc version for Linux cargo-zigbuild (default: 2.31)
  OPENSSL_VERSION     OpenSSL version to auto-build if needed (default: 3.4.1)

Examples:
  $(basename "$0")                             # Build all 5 services for host OS
  $(basename "$0") --target all                # Build all 5 services for macOS + Linux x86_64
  $(basename "$0") -t linux mononoke scs_server
EOF
}

log() {
	printf '\033[1;34m==>\033[0m %s\n' "$*"
}

err() {
	printf '\033[1;31merror:\033[0m %s\n' "$*" >&2
	exit 1
}

while [[ $# -gt 0 ]]; do
	case "$1" in
		-t|--target)
			[[ $# -ge 2 ]] || err "missing argument for $1"
			TARGET="$2"
			shift 2
			;;
		-p|--profile)
			[[ $# -ge 2 ]] || err "missing argument for $1"
			PROFILE="$2"
			shift 2
			;;
		-o|--out-dir)
			[[ $# -ge 2 ]] || err "missing argument for $1"
			DIST_ROOT="$2"
			CACHE_DIR="${DIST_ROOT}/.cache"
			shift 2
			;;
		-h|--help)
			usage
			exit 0
			;;
		-*)
			err "unknown option: $1 (use --help)"
			;;
		*)
			BINS+=("$1")
			shift
			;;
	esac
done

if [[ -z "${TARGET}" ]]; then
	if [[ "$(uname -s)" == "Darwin" ]]; then
		TARGET="macos"
	else
		TARGET="linux"
	fi
fi

case "${TARGET}" in
	macos|linux|all) ;;
	*) err "invalid target '${TARGET}': expected macos, linux, or all" ;;
esac

case "${PROFILE}" in
	release|dev) ;;
	*) err "invalid profile '${PROFILE}': expected release or dev" ;;
esac

if [[ ${#BINS[@]} -eq 0 ]]; then
	BINS=("${DEFAULT_BINS[@]}")
fi

for b in "${BINS[@]}"; do
	case "$b" in
		mononoke|scs_server|scsc|git_server|lfs_server) ;;
		*) err "unknown binary '$b' (valid: ${DEFAULT_BINS[*]})" ;;
	esac
done

[[ -f "${MONONOKE_MANIFEST}" ]] || err "Mononoke manifest not found at ${MONONOKE_MANIFEST}"
command -v cargo >/dev/null 2>&1 || err "cargo not found in PATH"

# Prepare thrift1 wrapper so fbthrift resolves repo-relative includes cleanly.
setup_thrift_wrapper() {
	local thrift_bin=""
	local thrift_inc=""

	if [[ -n "${FBTHRIFT_BIN:-}" && -x "${FBTHRIFT_BIN}" ]]; then
		thrift_bin="${FBTHRIFT_BIN}"
	elif command -v brew >/dev/null 2>&1 && [[ -x "$(brew --prefix fbthrift 2>/dev/null || true)/bin/thrift1" ]]; then
		local prefix
		prefix="$(brew --prefix fbthrift)"
		thrift_bin="${prefix}/bin/thrift1"
		thrift_inc="${prefix}/include"
	elif command -v thrift1 >/dev/null 2>&1; then
		thrift_bin="$(command -v thrift1)"
	else
		err "thrift1 (fbthrift) not found. On macOS: brew install fbthrift"
	fi

	THRIFT_WRAPPER="$(mktemp "${TMPDIR:-/tmp}/milo-thrift-wrapper.XXXXXX.sh")"
	trap 'rm -f "${THRIFT_WRAPPER:-}"' EXIT

	if [[ -n "${thrift_inc}" && -d "${thrift_inc}" ]]; then
		cat > "${THRIFT_WRAPPER}" <<EOF
#!/bin/sh
exec "${thrift_bin}" -I "${REPO_ROOT}" -I "${thrift_inc}" "\$@"
EOF
	else
		cat > "${THRIFT_WRAPPER}" <<EOF
#!/bin/sh
exec "${thrift_bin}" -I "${REPO_ROOT}" "\$@"
EOF
	fi
	chmod +x "${THRIFT_WRAPPER}"
	export THRIFT="${THRIFT_WRAPPER}"
	log "Using thrift1: ${thrift_bin}"
}

# Build or locate static OpenSSL for Linux x86_64 cross-compilation from macOS.
ensure_linux_openssl() {
	if [[ -n "${OPENSSL_LINUX_DIR:-}" && -f "${OPENSSL_LINUX_DIR}/lib/libssl.a" ]]; then
		echo "${OPENSSL_LINUX_DIR}"
		return
	fi

	local prefix="${CACHE_DIR}/openssl-linux-x86_64-${OPENSSL_VERSION}"
	if [[ -f "${prefix}/lib/libssl.a" || -f "${prefix}/lib64/libssl.a" ]]; then
		echo "${prefix}"
		return
	fi

	command -v zig >/dev/null 2>&1 || err "zig is required to cross-compile static OpenSSL for Linux"
	command -v curl >/dev/null 2>&1 || err "curl is required to download OpenSSL ${OPENSSL_VERSION}"

	log "Cross-compiling static OpenSSL ${OPENSSL_VERSION} for x86_64-linux-gnu.${GLIBC_VERSION}..."
	local workdir="${CACHE_DIR}/openssl-src"
	mkdir -p "${workdir}" "${prefix}"

	local tarball="${workdir}/openssl-${OPENSSL_VERSION}.tar.gz"
	if [[ ! -f "${tarball}" ]]; then
		curl -fsSL "https://github.com/openssl/openssl/releases/download/openssl-${OPENSSL_VERSION}/openssl-${OPENSSL_VERSION}.tar.gz" -o "${tarball}"
	fi

	local srcdir="${workdir}/openssl-${OPENSSL_VERSION}"
	rm -rf "${srcdir}"
	tar -xzf "${tarball}" -C "${workdir}"

	(
		cd "${srcdir}"
		export CC="zig cc -target x86_64-linux-gnu.${GLIBC_VERSION}"
		export AR="zig ar"
		export RANLIB="zig ranlib"
		./Configure linux-x86_64 no-shared no-tests no-docs --prefix="${prefix}" --libdir=lib >&2
		make -j"$(sysctl -n hw.ncpu 2>/dev/null || nproc)" >&2
		make install_sw >&2
	)

	echo "${prefix}"
}

find_libz_include_dir() {
	local cargo_home="${CARGO_HOME:-$HOME/.cargo}"
	local found
	found="$(find "${cargo_home}/registry/src" -maxdepth 4 -type d -path "*/libz-sys-*/src/zlib" 2>/dev/null | sort -V | tail -n 1 || true)"
	echo "${found}"
}

cargo_pkg_args() {
	local args=()
	for b in "${BINS[@]}"; do
		args+=(-p "$b")
	done
	printf '%s\n' "${args[@]}"
}

build_macos() {
	[[ "$(uname -s)" == "Darwin" ]] || err "macOS target can only be built on macOS"
	local arch
	arch="$(uname -m)"
	local rust_target="aarch64-apple-darwin"
	local out_dir="${DIST_ROOT}/mononoke-macos-arm64"
	if [[ "${arch}" == "x86_64" ]]; then
		rust_target="x86_64-apple-darwin"
		out_dir="${DIST_ROOT}/mononoke-macos-x86_64"
	fi

	local profile_flag=()
	local profile_dir="debug"
	if [[ "${PROFILE}" == "release" ]]; then
		profile_flag=(--release)
		profile_dir="release"
	fi

	local pkg_args=()
	while IFS= read -r line; do
		pkg_args+=("$line")
	done < <(cargo_pkg_args)

	log "Building [${BINS[*]}] for macOS (${rust_target}, ${PROFILE})..."
	cargo build \
		--manifest-path "${MONONOKE_MANIFEST}" \
		"${profile_flag[@]}" \
		"${pkg_args[@]}"

	mkdir -p "${out_dir}"
	local target_bin_dir="${REPO_ROOT}/eden/mononoke/target/${profile_dir}"
	for b in "${BINS[@]}"; do
		cp -f "${target_bin_dir}/${b}" "${out_dir}/${b}"
		chmod +x "${out_dir}/${b}"
	done

	log "Packaged macOS binaries in ${out_dir}:"
	ls -lh "${out_dir}"
}

build_linux() {
	local out_dir="${DIST_ROOT}/mononoke-linux-x86_64"
	local profile_flag=()
	local profile_dir="debug"
	if [[ "${PROFILE}" == "release" ]]; then
		profile_flag=(--release)
		profile_dir="release"
	fi

	local pkg_args=()
	while IFS= read -r line; do
		pkg_args+=("$line")
	done < <(cargo_pkg_args)

	if [[ "$(uname -s)" == "Linux" && "$(uname -m)" == "x86_64" ]]; then
		log "Building [${BINS[*]}] natively for Linux x86_64 (${PROFILE})..."
		cargo build \
			--manifest-path "${MONONOKE_MANIFEST}" \
			"${profile_flag[@]}" \
			"${pkg_args[@]}"

		mkdir -p "${out_dir}"
		local target_bin_dir="${REPO_ROOT}/eden/mononoke/target/${profile_dir}"
		for b in "${BINS[@]}"; do
			cp -f "${target_bin_dir}/${b}" "${out_dir}/${b}"
			chmod +x "${out_dir}/${b}"
		done
	else
		command -v cargo-zigbuild >/dev/null 2>&1 || err "cargo-zigbuild not found (install: cargo install cargo-zigbuild)"
		command -v zig >/dev/null 2>&1 || err "zig not found (install: brew install zig)"

		if ! rustup target list --installed | grep -qx "x86_64-unknown-linux-gnu"; then
			log "Installing Rust target x86_64-unknown-linux-gnu..."
			rustup target add x86_64-unknown-linux-gnu
		fi

		local openssl_prefix
		openssl_prefix="$(ensure_linux_openssl)"
		local openssl_lib="${openssl_prefix}/lib"
		[[ -d "${openssl_lib}" ]] || openssl_lib="${openssl_prefix}/lib64"

		# Ensure cargo registry has libz-sys sources so git_delta finds zlib.h when cross-compiling.
		local zlib_inc
		zlib_inc="$(find_libz_include_dir)"
		if [[ -z "${zlib_inc}" ]]; then
			log "Fetching Cargo dependencies to locate libz-sys zlib headers..."
			cargo fetch --manifest-path "${MONONOKE_MANIFEST}"
			zlib_inc="$(find_libz_include_dir)"
		fi

		local extra_cflags=""
		if [[ -n "${zlib_inc}" ]]; then
			extra_cflags="-I${zlib_inc}"
		fi

		log "Cross-compiling [${BINS[*]}] for x86_64-unknown-linux-gnu.${GLIBC_VERSION} (${PROFILE})..."
		(
			export OPENSSL_STATIC=1
			export OPENSSL_DIR="${openssl_prefix}"
			export OPENSSL_LIB_DIR="${openssl_lib}"
			export OPENSSL_INCLUDE_DIR="${openssl_prefix}/include"
			export LIBZ_SYS_STATIC=1
			export PKG_CONFIG_ALLOW_CROSS=1
			if [[ -n "${extra_cflags}" ]]; then
				export CFLAGS_x86_64_unknown_linux_gnu="${extra_cflags} ${CFLAGS_x86_64_unknown_linux_gnu:-}"
			fi

			cargo zigbuild \
				--manifest-path "${MONONOKE_MANIFEST}" \
				--target "x86_64-unknown-linux-gnu.${GLIBC_VERSION}" \
				"${profile_flag[@]}" \
				"${pkg_args[@]}"
		)

		mkdir -p "${out_dir}"
		local target_bin_dir="${REPO_ROOT}/eden/mononoke/target/x86_64-unknown-linux-gnu/${profile_dir}"
		for b in "${BINS[@]}"; do
			cp -f "${target_bin_dir}/${b}" "${out_dir}/${b}"
			chmod +x "${out_dir}/${b}"
		done
	fi

	log "Packaged Linux binaries in ${out_dir}:"
	ls -lh "${out_dir}"
}

setup_thrift_wrapper

case "${TARGET}" in
	macos)
		build_macos
		;;
	linux)
		build_linux
		;;
	all)
		build_macos
		build_linux
		;;
esac

log "Done."
