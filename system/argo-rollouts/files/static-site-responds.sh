#!/bin/sh
# Before a blue-green switch (static-site-responds): the preview's page and every same-origin stylesheet, script, icon
# and image it names (srcset's candidates too), and every url() its stylesheets name (fonts, backgrounds), must answer
# 2xx: a redirect is not an answer. A page whose hashed stylesheet is missing would load unstyled; other origins (a
# CDN font) are not ours to check. Env: URL, the page (http://<service>.<namespace>:<port>/); SITE_ORIGIN, the site's
# public origin (https://www.<domain>): a Hugo baseURL names assets by it, so they are fetched from the preview. POSIX
# sh, curl, grep, sed: what the curl image has
set -u
origin=$(printf '%s' "$URL" | sed -E 's#^(https?://[^/]+).*#\1#')
site=${SITE_ORIGIN:-$origin}
site_host=${site#*://}
dir=$(printf '%s' "$URL" | sed -E 's#[^/]*$##')
# 2xx only (curl -f lets a 3xx through); --globoff: [ or { in an asset's name is a character, not a curl range
get() {
	code=$(curl -sS --globoff -o "$2" -w '%{http_code}' --max-time 10 --retry 3 --retry-all-errors "$1") || return 1
	case $code in 2??) return 0 ;; *) return 1 ;; esac
}

page=$(mktemp)
if ! get "$URL" "$page"; then
	echo "$URL: no 2xx"
	exit 1
fi
# The "coming soon" page (apps/blog.yaml) on a preview: expected while the app runs the placeholder's own server
# (COMING_SOON=allowed: a bump of it), otherwise its release file left it mounted over the site
if grep -q 'name="homelab-coming-soon"' "$page"; then
	if [ "${COMING_SOON:-refused}" = allowed ]; then
		echo "$URL: the coming soon page, before the first promotion"
		exit 0
	fi
	echo "$URL: the coming soon page, not the site"
	exit 1
fi
failed=0
checked=0
# A value double-quoted, single-quoted or bare (hugo --minify drops the quotes: href=/assets/css/stylesheet.<hash>.css)
refs=$(mktemp)
tags=$(mktemp)
grep -oiE '<(link|script|img|source)[^>]*>' "$page" >"$tags"
grep -oiE "(href|src)=(\"[^\"]*\"|'[^']*'|[^ >\"']+)" "$tags" |
	sed -E "s/^[^=]*=//; s/^[\"']//; s/[\"']\$//" >"$refs"
# srcset: comma-separated candidates, each a URL and an optional descriptor (480w, 2x)
grep -oiE "srcset=(\"[^\"]*\"|'[^']*')" "$tags" |
	sed -E "s/^[^=]*=//; s/^[\"']//; s/[\"']\$//" | tr ',' '\n' |
	sed -E 's/^[[:space:]]+//; s/[[:space:]].*$//' | grep -v '^$' >>"$refs"

# resolve <ref> <base directory>: the URL to fetch from the preview, or nothing for another origin
resolve() {
	case $1 in
	data:* | '#'* | mailto:*) ;;
	"$origin"/*) echo "$1" ;;
	"$site"/*) echo "$origin${1#"$site"}" ;;
	//"$site_host"/*) echo "$origin${1#//"$site_host"}" ;;
	http://* | https://* | //*) ;; # another origin
	/*) echo "$origin$1" ;;
	*) echo "$2$1" ;;
	esac
}
# check <ref> <target> [file]: one asset answers 2xx, kept in file when given
check() {
	checked=$((checked + 1))
	if ! get "$2" "${3:-/dev/null}" 2>/dev/null; then
		echo "$1 ($2): no 2xx"
		failed=1
		return 1
	fi
}
sheet=$(mktemp)
while IFS= read -r ref; do
	target=$(resolve "$ref" "$dir")
	[ -n "$target" ] || continue
	case $target in
	*.css | *.css\?*)
		check "$ref" "$target" "$sheet" || continue
		# A stylesheet's url()s resolve against its own directory
		base=$(printf '%s' "${target%%\?*}" | sed -E 's#[^/]*$##')
		grep -oE 'url\([^)]*\)' "$sheet" | sed -E "s/^url\(//; s/\)\$//; s/^[\"']//; s/[\"']\$//" | while IFS= read -r url; do
			asset=$(resolve "$url" "$base")
			[ -n "$asset" ] || continue
			get "$asset" /dev/null 2>/dev/null || echo "$url ($asset, from $ref): no 2xx"
		done >"$sheet.failed"
		if [ -s "$sheet.failed" ]; then
			cat "$sheet.failed"
			failed=1
		fi
		;;
	*) check "$ref" "$target" || true ;;
	esac
done <"$refs"
# A page naming nothing on its origin checked nothing (a baseURL other than SITE_ORIGIN?): refused rather than passed
if [ "$checked" = 0 ]; then
	echo "$URL names no asset on $site or $origin: nothing was checked"
	exit 1
fi
[ "$failed" = 0 ] && echo "$URL and its $checked assets answered"
exit "$failed"
