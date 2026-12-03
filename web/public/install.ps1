# Installs the `tunnel` CLI on Windows (PowerShell 5.1+ or PowerShell 7).
#
#   irm https://mytunnel.vercel.app/install.ps1 | iex
#
# Optional environment: TUNNEL_VERSION, TUNNEL_INSTALL_DIR, TUNNEL_REPO

$ErrorActionPreference = 'Stop'
[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

function Install-Tunnel {
    $repo    = if ($env:TUNNEL_REPO) { $env:TUNNEL_REPO } else { 'humairaambreen/tunnel' }
    $version = if ($env:TUNNEL_VERSION) { $env:TUNNEL_VERSION } else { 'latest' }
    $dir     = if ($env:TUNNEL_INSTALL_DIR) { $env:TUNNEL_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA 'Programs\tunnel' }

    $arch = switch ($env:PROCESSOR_ARCHITECTURE) {
        'AMD64' { 'amd64' }
        'ARM64' { 'arm64' }
        'x86'   { if ($env:PROCESSOR_ARCHITEW6432 -eq 'AMD64') { 'amd64' } else { '386' } }
        default { throw "unsupported CPU: $env:PROCESSOR_ARCHITECTURE" }
    }

    $asset = "tunnel_windows_$arch.zip"
    $base  = if ($version -eq 'latest') { "https://github.com/$repo/releases/latest/download" }
             else { "https://github.com/$repo/releases/download/$version" }

    $tmp = Join-Path ([IO.Path]::GetTempPath()) ("tunnel-" + [Guid]::NewGuid())
    New-Item -ItemType Directory -Path $tmp | Out-Null
    try {
        Write-Host "  downloading $asset"
        $ProgressPreference = 'SilentlyContinue'   # progress bars make Invoke-WebRequest very slow on 5.1
        Invoke-WebRequest "$base/$asset" -OutFile (Join-Path $tmp $asset) -UseBasicParsing

        try {
            $sums = (Invoke-WebRequest "$base/checksums.txt" -UseBasicParsing).Content -split "`n"
            $line = $sums | Where-Object { $_ -match " $([regex]::Escape($asset))\s*$" } | Select-Object -First 1
            if ($line) {
                $want = ($line -split '\s+')[0].ToLower()
                $got  = (Get-FileHash (Join-Path $tmp $asset) -Algorithm SHA256).Hash.ToLower()
                if ($want -ne $got) { throw 'checksum mismatch, refusing to install' }
            }
        } catch [System.Net.WebException] { }   # no checksums published: carry on

        Expand-Archive (Join-Path $tmp $asset) -DestinationPath $tmp -Force
        New-Item -ItemType Directory -Force -Path $dir | Out-Null
        Copy-Item (Join-Path $tmp 'tunnel.exe') (Join-Path $dir 'tunnel.exe') -Force
    }
    finally {
        Remove-Item $tmp -Recurse -Force -ErrorAction SilentlyContinue
    }

    $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
    if (($userPath -split ';') -notcontains $dir) {
        [Environment]::SetEnvironmentVariable('Path', (($userPath, $dir | Where-Object { $_ }) -join ';'), 'User')
        Write-Host "  added $dir to your PATH"
    }
    $env:Path = "$env:Path;$dir"   # works in this window straight away

    Write-Host "  installed $dir\tunnel.exe"
    Write-Host "  done. Try:  tunnel 3000"
}

Install-Tunnel
