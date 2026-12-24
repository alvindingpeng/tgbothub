#!/usr/bin/env bash
set -euo pipefail
release_id="${1:?usage: $0 <release-id> <artifact-dir> <frontend-zip>}"
artifact_dir="${2:?usage: $0 <release-id> <artifact-dir> <frontend-zip>}"
frontend_zip="${3:?usage: $0 <release-id> <artifact-dir> <frontend-zip>}"
root="${TBH_ROOT:-/opt/telegrambothub}"
release="$root/releases/$release_id"
previous="$(readlink -f "$root/current")"
version="$(cat "$artifact_dir/VERSION" 2>/dev/null || echo unknown)"
install -d "$release/opt" "$release/www"
install -m 0755 "$artifact_dir/server" "$release/opt/server"
install -m 0755 "$artifact_dir/bot-worker" "$release/opt/bot-worker"
cp -a "$artifact_dir/migrations" "$release/opt/"
python3 -m zipfile -e "$frontend_zip" "$release/www"
printf '%s\n' "$version" > "$release/VERSION"
printf 'version=%s\nrelease=%s\n' "$version" "$release_id" > "$release/RELEASE"
if [ ! -d "$release/www/node_modules" ]; then
  if cmp -s "$release/www/package-lock.json" "$previous/www/package-lock.json" && [ -d "$previous/www/node_modules" ]; then
    cp -al "$previous/www/node_modules" "$release/www/node_modules"
  else
    (cd "$release/www" && npm ci --ignore-scripts=false)
  fi
fi
test -x "$release/opt/server"
test -s "$release/www/.next/BUILD_ID"
install -d -o telegrambothub -g telegrambothub "$release/www/.next/cache"
chown -R telegrambothub:telegrambothub "$release"
chmod -R u+rwX,g+rX "$release"
chmod 0755 "$release/opt/server" "$release/opt/bot-worker"
echo "$release"
