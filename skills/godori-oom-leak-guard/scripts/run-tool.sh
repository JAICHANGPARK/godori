#!/usr/bin/env sh
set -eu

script_dir="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd -P)"

cli_version="$(tr -d '\r\n' < "${script_dir}/VERSION")"
module_path="github.com/JAICHANGPARK/godori/cmd/godori"
binary_name="godori"

if [ -n "${XDG_CACHE_HOME:-}" ]; then
	cache_root="${XDG_CACHE_HOME}/godori"
elif [ -n "${HOME:-}" ]; then
	cache_root="${HOME}/.cache/godori"
else
	echo "godori: HOME or XDG_CACHE_HOME must be set" >&2
	exit 1
fi

# GODORI_DEV runs the binary built by `make dev-install`.
if [ -n "${GODORI_DEV:-}" ]; then
	dev_binary="${cache_root}/dev/${binary_name}"
	if [ ! -x "${dev_binary}" ]; then
		echo "godori: GODORI_DEV is set but no dev build found; run make dev-install" >&2
		exit 1
	fi
	exec "${dev_binary}" "$@"
fi

# When invoked inside a godori source checkout (skills/... or .agents/skills/...),
# auto-build the local binary if missing or stale.
for candidate in "${script_dir}/../../.." "${script_dir}/../../../.."; do
	if [ -d "${candidate}/cmd/godori" ] && [ -f "${candidate}/go.mod" ]; then
		repo_root="$(CDPATH= cd -- "${candidate}" && pwd -P)"
		local_bin="${repo_root}/bin/${binary_name}"
		needs_build=0
		if [ ! -x "${local_bin}" ]; then
			needs_build=1
		elif [ -n "$(find "${repo_root}/cmd" "${repo_root}/internal" "${repo_root}/go.mod" -type f -newer "${local_bin}" 2>/dev/null | head -n 1)" ]; then
			needs_build=1
		fi
		if [ "${needs_build}" -eq 1 ]; then
			mkdir -p "${repo_root}/bin"
			(cd "${repo_root}" && go build -o "${local_bin}" ./cmd/godori)
		fi
		exec "${local_bin}" "$@"
	fi
done

install_dir="${cache_root}/${cli_version}"
binary_path="${install_dir}/${binary_name}"

if [ ! -x "${binary_path}" ]; then
	if command -v go >/dev/null 2>&1; then
		tmp_dir="${install_dir}.tmp.$$"
		rm -rf "${tmp_dir}"
		mkdir -p "${tmp_dir}"
		trap 'rm -rf "${tmp_dir}"' EXIT HUP INT TERM

		echo "godori: installing ${module_path}@${cli_version} into ${install_dir}" >&2

		if (
			cd "${tmp_dir}" &&
			GOFLAGS= GOWORK=off CGO_ENABLED=0 GOBIN="${tmp_dir}" go install -trimpath -ldflags="-s -w" "${module_path}@${cli_version}"
		) && [ -x "${tmp_dir}/${binary_name}" ]; then
			tmp_binary="${tmp_dir}/${binary_name}"
			actual_version="$("${tmp_binary}" --version 2>/dev/null || true)"
			case "${actual_version}" in
				*"${cli_version}"*)
					mkdir -p "${install_dir}"
					mv "${tmp_binary}" "${binary_path}.tmp.$$"
					mv "${binary_path}.tmp.$$" "${binary_path}"
					rm -rf "${tmp_dir}"
					;;
				*)
					echo "godori: installed ${actual_version:-unknown version}, expected ${cli_version}" >&2
					rm -rf "${tmp_dir}"
					;;
			esac
		else
			rm -rf "${tmp_dir}"
		fi
	fi

	if [ ! -x "${binary_path}" ]; then
		if command -v "${binary_name}" >/dev/null 2>&1; then
			exec "${binary_name}" "$@"
		fi
		echo "godori: failed to install ${module_path}@${cli_version}; install Go or run: go install ${module_path}@latest" >&2
		exit 1
	fi
fi

exec "${binary_path}" "$@"
