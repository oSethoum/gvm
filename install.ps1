$ErrorActionPreference = "Stop"
$repo = "oSethoum/gvm"
$installDir = if ($env:GVM_INSTALL_DIR) { $env:GVM_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA "gvm\bin" }
New-Item -ItemType Directory -Force -Path $installDir | Out-Null

function Get-LatestGvmTag {
  param($Repo)
  if ($env:GVM_VERSION) { return $env:GVM_VERSION }
  try {
    $release = Invoke-RestMethod "https://api.github.com/repos/$Repo/releases/latest"
    if ($release.tag_name) { return $release.tag_name }
  } catch {}
  try {
    $r = Invoke-WebRequest -UseBasicParsing -MaximumRedirection 5 -Uri "https://github.com/$Repo/releases/latest"
    $uri = $null
    try { $uri = $r.BaseResponse.RequestMessage.RequestUri.AbsoluteUri } catch {}
    if (-not $uri) { try { $uri = $r.BaseResponse.ResponseUri.AbsoluteUri } catch {} }
    if (-not $uri) { $uri = $r.Headers.Location }
    if ($uri -match '/tag/([^/]+)$') { return $Matches[1] }
  } catch {}
  return $null
}

$tag = Get-LatestGvmTag -Repo $repo
if (-not $tag) { throw "Could not determine latest gvm release. Check internet/GitHub access, or set GVM_VERSION (e.g. v0.1.13) and rerun." }
$arch = if ([Environment]::Is64BitOperatingSystem) { "amd64" } else { "386" }
$assetName = "gvm_$($tag.TrimStart('v'))_windows_${arch}.zip"
$url = "https://github.com/$repo/releases/download/$tag/$assetName"

$tmp = Join-Path $env:TEMP "gvm.zip"
Invoke-WebRequest -Uri $url -OutFile $tmp
Expand-Archive -Path $tmp -DestinationPath $installDir -Force
Remove-Item $tmp

# Refresh current session PATH
if (-not ($env:PATH -split ';' | Where-Object { $_ -eq $installDir })) {
    $env:PATH = $env:PATH + ";$installDir"
}
if ($env:GOBIN -and -not ($env:PATH -split ';' | Where-Object { $_ -eq $env:GOBIN })) {
    $env:PATH = $env:PATH + ";$env:GOBIN"
}
if (-not ($env:PATH -split ';' | Where-Object { $_ -eq '%GOBIN%' })) {
    $env:PATH = $env:PATH + ";%GOBIN%"
}

# Persist to user PATH
$userPath = [Environment]::GetEnvironmentVariable("PATH", "User")
if (-not $userPath) { $userPath = "" }
if (-not ($userPath -split ';' | Where-Object { $_ -eq $installDir })) {
    $newPath = if ($userPath) { "$userPath;$installDir" } else { $installDir }
    [Environment]::SetEnvironmentVariable("PATH", $newPath, "User")
    $userPath = $newPath
}
if ($env:GOBIN -and -not ($userPath -split ';' | Where-Object { $_ -eq $env:GOBIN })) {
    $newPath = if ($userPath) { "$userPath;$env:GOBIN" } else { $env:GOBIN }
    [Environment]::SetEnvironmentVariable("PATH", $newPath, "User")
    $userPath = $newPath
}
if (-not ($userPath -split ';' | Where-Object { $_ -eq '%GOBIN%' })) {
    $newPath = if ($userPath) { "$userPath;%GOBIN%" } else { "%GOBIN%" }
    [Environment]::SetEnvironmentVariable("PATH", $newPath, "User")
    $userPath = $newPath
}

Write-Host "Installed gvm $tag to $installDir\gvm.exe"
Write-Host "Tip: you can set GVM_VERSION to install a specific version."
Write-Host "gvm is ready in this terminal. For other terminals, restart or run: `$env:PATH = '$installDir;' + `$env:PATH"
