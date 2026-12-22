# Run on a Windows x64 build machine with a clean global DSH installation and Inno Setup 6.3+.
# Candidate recipe only. Native Windows testing is still required.
$ErrorActionPreference = 'Stop'
$node = (Get-Command node.exe -CommandType Application).Source
$platform = & $node -p "process.platform + '-' + process.arch"
if ($platform -ne 'win32-x64') { throw 'Use native Windows x64 Node.js' }
$root = (& npm.cmd root -g).Trim()
$dsh = Join-Path $root '@deepseek-ai\dsh'
$version = (Get-Content -LiteralPath (Join-Path $dsh 'package.json') -Raw | ConvertFrom-Json).version
if ($version -ne '0.3.0-rc.4') { throw 'Expected @deepseek-ai/dsh 0.3.0-rc.4' }
$cliVersion = & $node (Join-Path $dsh 'lib\bin.js') --version
if ($LASTEXITCODE -ne 0 -or $cliVersion -ne $version) { throw 'DSH runtime check failed' }
$compiler = (Get-Command ISCC.exe -CommandType Application).Source
$license = Join-Path (Split-Path -Parent $node) 'LICENSE'
if (!(Test-Path -LiteralPath $license)) { throw 'Missing the Node distribution LICENSE' }
$output = Join-Path $PSScriptRoot '..\..\artifacts'
[void](New-Item -ItemType Directory -Path $output -Force)
& $compiler "/DNodeExe=$node" "/DNodeLicense=$license" "/DDshDir=$dsh" "/O$output" (Join-Path $PSScriptRoot 'client.iss')
if ($LASTEXITCODE -ne 0) { throw 'Installer compilation failed' }
