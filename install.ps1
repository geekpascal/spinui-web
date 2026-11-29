# Install SpinUI on Windows. In PowerShell:
#
#   irm https://raw.githubusercontent.com/geekpascal/spinui-web/main/install.ps1 | iex
#
# Downloads the latest release for this PC (x64 or ARM64), checks it against
# the SHA-256 published with the release, installs spinui.exe into
# %LOCALAPPDATA%\Programs\SpinUI and adds that folder to your PATH. No admin
# rights are needed. Set SPINUI_INSTALL_DIR to install somewhere else.
#
# Works in Windows PowerShell 5.1 and PowerShell 7. Keep this file ASCII:
# Windows PowerShell reads a .ps1 without a BOM as ANSI, where the bytes of
# characters such as a check mark turn into quote marks and break parsing.

function Install-SpinUI {
    $ErrorActionPreference = 'Stop'
    # Invoke-WebRequest is many times slower with its progress bar on.
    $ProgressPreference = 'SilentlyContinue'
    # Windows PowerShell 5.1 may not offer TLS 1.2 by default; GitHub needs it.
    [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

    $base = 'https://github.com/geekpascal/spinui-web/releases/latest/download'
    if ($env:SPINUI_RELEASE_BASE) { $base = $env:SPINUI_RELEASE_BASE.TrimEnd('/') }
    $dir = Join-Path $env:LOCALAPPDATA 'Programs\SpinUI'
    if ($env:SPINUI_INSTALL_DIR) { $dir = $env:SPINUI_INSTALL_DIR }

    Write-Host ''
    Write-Host '  SpinUI installer' -ForegroundColor Magenta
    Write-Host ''

    $arch = $env:PROCESSOR_ARCHITECTURE
    try { $arch = [System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture.ToString() } catch { }
    # Windows on ARM also runs x64 programs, so it can fall back to the x64
    # build when a release has no ARM one.
    switch -Regex ($arch) {
        '^(Arm64|ARM64)$' { $platforms = @('windows_arm64', 'windows_amd64') }
        '^(X64|AMD64)$' { $platforms = @('windows_amd64') }
        default { throw "There is no SpinUI build for $arch Windows." }
    }

    $tmp = Join-Path ([IO.Path]::GetTempPath()) ('spinui-install-' + [guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Path $tmp | Out-Null
    try {
        Invoke-WebRequest -UseBasicParsing -Uri "$base/checksums.txt" -OutFile (Join-Path $tmp 'checksums.txt')
        $sums = Get-Content (Join-Path $tmp 'checksums.txt')
        $zipName = $null
        $want = $null
        foreach ($platform in $platforms) {
            $candidate = "spinui_$platform.zip"
            $pattern = '^\s*([0-9a-fA-F]{64})\s+\*?' + [regex]::Escape($candidate) + '\s*$'
            foreach ($line in $sums) {
                if ($line -match $pattern) { $want = $Matches[1].ToLower(); break }
            }
            if ($want) { $zipName = $candidate; break }
        }
        if (-not $zipName) { throw "The latest release has no build for $arch Windows." }

        Write-Host "  Downloading $zipName"
        Invoke-WebRequest -UseBasicParsing -Uri "$base/$zipName" -OutFile (Join-Path $tmp $zipName)
        $got = (Get-FileHash -Algorithm SHA256 -Path (Join-Path $tmp $zipName)).Hash.ToLower()
        if ($got -ne $want) {
            throw "$zipName does not match the SHA-256 published with the release, so it was not installed."
        }

        $unpacked = Join-Path $tmp 'unpacked'
        Expand-Archive -Path (Join-Path $tmp $zipName) -DestinationPath $unpacked
        $exe = Join-Path $unpacked 'spinui.exe'
        if (-not (Test-Path $exe)) { throw "$zipName has no spinui.exe." }
        $version = (& $exe version | Out-String).Trim() -replace '^spinui\s+', ''
        if ($LASTEXITCODE -ne 0) { throw 'The downloaded spinui.exe does not run on this PC.' }

        New-Item -ItemType Directory -Force -Path $dir | Out-Null
        $target = Join-Path $dir 'spinui.exe'
        # A running spinui.exe can be renamed but not overwritten, so move the
        # old one aside; SpinUI deletes it the next time it starts.
        Get-ChildItem -Path $dir -Filter 'spinui.exe.old*' -ErrorAction SilentlyContinue |
            Remove-Item -Force -ErrorAction SilentlyContinue
        if (Test-Path $target) {
            Move-Item -Path $target -Destination ("$target.old-" + [guid]::NewGuid().ToString('N').Substring(0, 8))
        }
        Copy-Item -Path $exe -Destination $target
    }
    finally {
        Remove-Item -Recurse -Force -Path $tmp -ErrorAction SilentlyContinue
    }

    Write-Host ''
    Write-Host "  Installed $target $version" -ForegroundColor Green

    # Add the folder to the user's PATH, keeping %VARIABLES% in existing
    # entries unexpanded (reading and writing the registry value directly).
    $key = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey('Environment', $true)
    $userPath = [string]$key.GetValue('Path', '', [Microsoft.Win32.RegistryValueOptions]::DoNotExpandEnvironmentNames)
    $entries = @($userPath -split ';' | Where-Object { $_ })
    if ($entries -notcontains $dir) {
        $key.SetValue('Path', (($entries + $dir) -join ';'), [Microsoft.Win32.RegistryValueKind]::ExpandString)
        $env:Path = "$env:Path;$dir"
        try {
            # Tell Explorer the environment changed, so new terminals see it.
            Add-Type -Namespace SpinUI -Name Env -MemberDefinition @'
[DllImport("user32.dll", SetLastError = true, CharSet = CharSet.Auto)]
public static extern IntPtr SendMessageTimeout(IntPtr hWnd, uint Msg, UIntPtr wParam, string lParam, uint fuFlags, uint uTimeout, out UIntPtr lpdwResult);
'@
            $result = [UIntPtr]::Zero
            [void][SpinUI.Env]::SendMessageTimeout([IntPtr]0xffff, 0x1A, [UIntPtr]::Zero, 'Environment', 2, 5000, [ref]$result)
        }
        catch { }
        Write-Host "  Added $dir to your PATH. Open a new terminal to use spinui there."
    }
    $key.Close()

    Write-Host ''
    Write-Host '  Next:'
    Write-Host '    spinui setup       add an API key (DeepSeek, Anthropic, OpenAI, ...) or pick a local model'
    Write-Host '    spinui             chat with the agent in any project folder'
    Write-Host '    spinui open .      open a folder in the browser IDE'
    Write-Host ''
}

try {
    Install-SpinUI
}
catch {
    # Write the reason instead of exiting: under `irm | iex`, exit would
    # close the user's PowerShell window.
    Write-Host ''
    Write-Host "  Error: $($_.Exception.Message)" -ForegroundColor Red
    Write-Host ''
    $global:LASTEXITCODE = 1
}
