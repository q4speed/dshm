#!/bin/zsh
# Finder launches this file without a guaranteed working directory or Node setup.
set -eu -o pipefail
cd -P -- "${0:A:h}/.."
path+=(/opt/homebrew/bin /usr/local/bin)
has_node() {
  command -v pnpm >/dev/null && node -e 'if (parseInt(process.versions.node) < 24) process.exit(1)' 2>/dev/null
}
if ! has_node; then
  path=("${NVM_DIR:-$HOME/.nvm}"/versions/node/v24.*/bin(NnOn) $path)
fi
if ! has_node; then
  print -u2 '请先安装 Node.js 24 和 pnpm，再重新启动。'
  exit 1
fi

# Only serialize startup. Release the lock when the new listener is ready.
mkdir -p .local
zmodload zsh/system
touch .local/launcher.lock
if ! zsystem flock -t 0 -f lockfd .local/launcher.lock 2>/dev/null; then
  print -u2 '管理端正在启动，请等待上一个窗口完成。'
  exit 1
fi

print '正在构建 1Panel DSH 管理端，启动成功后将自动打开控制台…'
make dev-accounts DEVSERVER_ARGS=-restart | while IFS= read -r line; do
  print -r -- "$line"
  if [[ "$line" == 'Local console  '* ]]; then
    zsystem flock -u "$lockfd"
    url=${line#'Local console  '}
    print '管理端已启动。请保留此窗口，按 Ctrl+C 可停止服务。'
    open "$url" || print -u2 '请在浏览器中手动打开上方的控制台地址。'
  fi
done
