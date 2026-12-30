#!/bin/zsh
# Launch the verified macOS build in a separate profile. Do not patch the signed app.
set -eu
cd -P -- "${0:A:h}"
path+=(/opt/homebrew/bin /usr/local/bin)
if ! node -e 'process.exit(Number(process.versions.node.split(".")[0]) < 24 ? 1 : 0)' 2>/dev/null; then
  path=("${NVM_DIR:-$HOME/.nvm}"/versions/node/v24.*/bin(NnOn) $path)
fi
if ! node -e 'process.exit(Number(process.versions.node.split(".")[0]) < 24 ? 1 : 0)' 2>/dev/null; then
  print -u2 '验证客户端需要 Node.js 24 或更高版本。'
  exit 1
fi
candidates=('/Applications/DeepSeek Harness.app' "$HOME/Applications/DeepSeek Harness.app"
            /private/tmp/dsh-desktop-check.*/DeepSeek\ Harness.app(N) /private/tmp/dsh-official.*/DeepSeek\ Harness.app(N))
if [[ -n "${DSH_EXECUTABLE:-}" ]]; then
  candidates=("${DSH_EXECUTABLE:h:h:h}")
fi
for app in "${candidates[@]}"; do
  [[ -x "$app/Contents/MacOS/DeepSeek Harness" ]] || continue
  /usr/bin/codesign --verify --deep --strict "$app" 2>/dev/null || continue
  signature=$(/usr/bin/codesign -dv --verbose=4 "$app" 2>&1)
  [[ "$signature" == *TeamIdentifier=NAN929V4UM* && "$signature" == *CDHash=906d4d66a20c93adb9d15fa0e9db9873b2f60f7a* ]] || continue
  export DSH_EXECUTABLE="$app/Contents/MacOS/DeepSeek Harness"
  print '正在启动 1Panel DSH 验证客户端。登录时请填写服务端根地址。'
  exec node desktop.mjs
done
print -u2 '未找到已验证的 macOS 版 DeepSeek Harness 0.3.0-rc.4。请安装匹配的官方应用，或通过 DSH_EXECUTABLE 指定其可执行文件。'
exit 1
