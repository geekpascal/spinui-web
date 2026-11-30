# Install SpinUI on Windows. In PowerShell:
#
#   irm https://raw.githubusercontent.com/geekpascal/spinui-web/main/install.ps1 | iex
#
# Downloads the latest release for this PC (x64 or ARM64), checks it against
# the SHA-256 published with the release, installs spinui.exe into
# %LOCALAPPDATA%\Programs\SpinUI and adds that folder to your PATH. No admin
# rights are needed. Set SPINUI_INSTALL_DIR to install somewhere else.
#
# In a console it shows its progress live; in a log it prints plain lines.
# NO_COLOR turns colour off; FORCE_COLOR draws the live view even into a log.
#
# Works in Windows PowerShell 5.1 and PowerShell 7. Keep this file ASCII:
# Windows PowerShell reads a .ps1 without a BOM as ANSI, where the bytes of
# characters such as a check mark turn into quote marks and break parsing.
# So the symbols it draws are made from their code points as it runs.

function Install-SpinUI {
    $ErrorActionPreference = 'Stop'
    # Invoke-WebRequest and Expand-Archive are much slower with their progress bars.
    $ProgressPreference = 'SilentlyContinue'
    # Windows PowerShell 5.1 may not offer TLS 1.2 by default; GitHub needs it.
    [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
    $clock = [Diagnostics.Stopwatch]::StartNew()

    $base = 'https://github.com/geekpascal/spinui-web/releases/latest/download'
    if ($env:SPINUI_RELEASE_BASE) { $base = $env:SPINUI_RELEASE_BASE.TrimEnd('/') }
    $dir = Join-Path $env:LOCALAPPDATA 'Programs\SpinUI'
    if ($env:SPINUI_INSTALL_DIR) { $dir = $env:SPINUI_INSTALL_DIR }

    # -- Look ----------------------------------------------------------------

    # Live (spinners, colour, a progress bar) on a console that reads escape
    # codes; plain lines in a log, the ISE or an old console.
    $redirected = $true
    try { $redirected = [Console]::IsOutputRedirected } catch { }
    $vt = $false
    try { $vt = [bool]$Host.UI.SupportsVirtualTerminal } catch { }
    $live = ($vt -and -not $redirected) -or [bool]$env:FORCE_COLOR
    $color = $live -and -not $env:NO_COLOR
    $e = [string][char]27

    function Chars([int[]]$codes) { -join ($codes | ForEach-Object { [char]$_ }) }
    if ($live -and ($env:WT_SESSION -or $env:TERM_PROGRAM)) {
        # Windows Terminal, VS Code and the like: their fonts draw all of these.
        $gOk = Chars 0x2713; $gNo = Chars 0x2717; $gMark = Chars 0x25C6
        $gFull = Chars 0x2501; $gEmpty = Chars 0x2500
        $gSpin = @(0x280B, 0x2819, 0x2839, 0x2838, 0x283C, 0x2834, 0x2826, 0x2827, 0x2807, 0x280F) | ForEach-Object { Chars $_ }
    }
    elseif ($live) {
        # The classic console's fonts have block shading but no braille.
        $gOk = Chars 0x221A; $gNo = 'x'; $gMark = Chars 0x2666
        $gFull = Chars 0x2588; $gEmpty = Chars 0x2591
        $gSpin = @('|', '/', '-', '\')
    }
    else {
        $gOk = '+'; $gNo = 'x'; $gMark = '*'; $gFull = '#'; $gEmpty = '-'; $gSpin = @('-')
    }
    # In a log, plain ASCII: whatever code page reads it.
    $gDot = '-'; $gMore = '...'; $sep = ', '
    if ($live) { $gDot = Chars 0x00B7; $gMore = Chars 0x2026; $sep = " $gDot " }

    function Sgr([string]$code) { if ($color) { "$e[${code}m" } else { '' } }
    $reset = Sgr 0; $bold = Sgr 1; $dim = Sgr '38;5;245'; $faint = Sgr '38;5;238'
    $green = Sgr '38;5;78'; $red = Sgr '38;5;203'

    # Blend t: the colour at t (0 to 1) along SpinUI's violet-to-cyan blend.
    function Blend([double]$t) {
        if (-not $color) { return '' }
        $r = [int](167 + (34 - 167) * $t); $gr = [int](139 + (211 - 139) * $t); $b = [int](250 + (238 - 250) * $t)
        "$e[38;2;$r;$gr;${b}m"
    }
    function Gradient([string]$text) {
        $n = [Math]::Max(1, $text.Length - 1)
        (-join (0..($text.Length - 1) | ForEach-Object { (Blend ($_ / $n)) + $text[$_] })) + $reset
    }

    $clear = ''
    if ($live) { $clear = "`r$e[K" }
    function Say([string]$text) { Write-Host ($clear + $text) }
    function Ok([string]$text) { Say "  $green$gOk$reset $text" }
    function Note([string]$text) { Say "  $dim$gDot $text$reset" }
    # Busy draws TEXT beside a spinner on frame FRAME, its colour sweeping
    # along the blend and back.
    function Busy([string]$text, [int]$frame = 0) {
        if (-not $live) { Note $text; return }
        $p = $frame % 16
        if ($p -gt 8) { $p = 16 - $p }
        Write-Host -NoNewline "$clear  $(Blend ($p / 8))$($gSpin[$frame % $gSpin.Count])$reset $text"
    }
    function Fail([string[]]$lines) { throw ($lines -join "`n") }

    $inv = [Globalization.CultureInfo]::InvariantCulture
    function Size([long]$n) {
        if ($n -ge 1MB) { return ($n / 1MB).ToString('0.0', $inv) + ' MB' }
        if ($n -ge 1KB) { return [Math]::Floor($n / 1KB).ToString($inv) + ' KB' }
        return "$n B"
    }
    function Secs([double]$s) { $s.ToString('0.0', $inv) + 's' }
    function Short([string]$path) {
        if ($env:LOCALAPPDATA -and $path.StartsWith($env:LOCALAPPDATA, [StringComparison]::OrdinalIgnoreCase)) {
            return '%LOCALAPPDATA%' + $path.Substring($env:LOCALAPPDATA.Length)
        }
        return $path
    }

    # The progress bar: as wide as fits, up to 30 cells; on a narrow console,
    # just the percentage.
    $width = 80
    try { if ([Console]::WindowWidth -gt 0) { $width = [Console]::WindowWidth } } catch { }
    $cells = $width - 58; $short = $false
    if ($cells -lt 12) { $cells = $width - 27; $short = $true }
    $cells = [Math]::Max(8, [Math]::Min(30, $cells))
    $paint = @(for ($k = 0; $k -lt $cells; $k++) { (Blend ($k / ($cells - 1))) + $gFull })
    $segment = -join (0..5 | ForEach-Object { (Blend ($_ / 5)) + $gFull })

    function Draw([long]$done, [long]$total, [double]$secs, [int]$frame) {
        $pct = ''
        if ($total -gt 0) {
            $n = [int][Math]::Min($cells, [Math]::Floor($done * $cells / $total))
            $bar = ''
            if ($n -gt 0) { $bar = -join $paint[0..($n - 1)] }
            $bar += $faint + ($gEmpty * ($cells - $n))
            $pct = [string][Math]::Floor($done * 100 / $total) + '%'
            $stats = (Size $done) + ' / ' + (Size $total)
        }
        else {
            $pos = $frame % ($cells - 5)
            $bar = $faint + ($gEmpty * $pos) + $segment + $faint + ($gEmpty * ($cells - 6 - $pos))
            $stats = Size $done
        }
        if ($secs -gt 0.3) { $stats += " $gDot " + (Size ([long]($done / $secs))) + '/s' }
        if ($pct) { $stats += " $gDot $pct" }
        if ($done -eq 0) { $stats = "Connecting$gMore" }
        if ($short) { $stats = $pct; if (-not $stats) { $stats = Size $done } }
        Busy "Downloading  $bar$reset  $dim$stats$reset" $frame
    }

    # Save URI to PATH and return its size. With -Bar it draws the progress
    # bar, with -Spin a spinner beside that text, both turning even while
    # nothing arrives. No answer in 30 seconds, or no data for a minute,
    # fails the download.
    function Save([string]$uri, [string]$path, [switch]$Bar, [string]$Spin = '') {
        $st = @{ frame = 0 }
        function Tick([long]$done, [long]$total, [double]$secs) {
            if (-not $live) { return }
            $st.frame++
            if ($Bar) { Draw $done $total $secs $st.frame }
            elseif ($Spin) { Busy $Spin $st.frame }
        }

        Tick 0 0 0
        $req = [Net.WebRequest]::Create($uri)
        $pending = $req.GetResponseAsync()
        $wait = [Diagnostics.Stopwatch]::StartNew()
        while (-not $pending.Wait(100)) {
            if ($wait.ElapsedMilliseconds -ge 30000) { $req.Abort(); throw 'No answer in 30 seconds.' }
            Tick 0 0 0
        }
        $resp = $pending.Result
        $in = $null; $out = $null
        try {
            $total = [long]$resp.ContentLength
            $in = $resp.GetResponseStream()
            $out = [IO.File]::Create($path)
            $buf = New-Object byte[] 65536
            $done = [long]0; $drawn = [long]0
            # The speed is timed from here, the first byte, not from connecting.
            $took = [Diagnostics.Stopwatch]::StartNew()
            while ($true) {
                $read = $in.ReadAsync($buf, 0, $buf.Length)
                $idle = [Diagnostics.Stopwatch]::StartNew()
                while (-not $read.Wait(100)) {
                    if ($idle.ElapsedMilliseconds -ge 60000) { throw 'No data arrived for a minute.' }
                    Tick $done $total $took.Elapsed.TotalSeconds
                    $drawn = $took.ElapsedMilliseconds
                }
                $n = $read.Result
                if ($n -le 0) { break }
                $out.Write($buf, 0, $n)
                $done += $n
                if ($took.ElapsedMilliseconds - $drawn -ge 100) {
                    Tick $done $total $took.Elapsed.TotalSeconds
                    $drawn = $took.ElapsedMilliseconds
                }
            }
            return $done
        }
        finally {
            if ($out) { $out.Close() }
            if ($in) { $in.Close() }
            $resp.Close()
        }
    }

    # Tag: the version GitHub's latest-release link redirects to, if it says.
    function Tag([string]$uri) {
        if ($uri -match '/download/(v[^/]+)/') { return $Matches[1] }
        try {
            $req = [Net.WebRequest]::Create($uri)
            if (-not ($req -is [Net.HttpWebRequest])) { return $null }
            $req.Method = 'HEAD'; $req.AllowAutoRedirect = $false; $req.Timeout = 10000
            $resp = $req.GetResponse()
            try { $loc = [string]$resp.Headers['Location'] } finally { $resp.Close() }
            if ($loc -match '/download/(v[^/]+)/') { return $Matches[1] }
        }
        catch { }
        return $null
    }
    function Reason($err) {
        $x = $err.Exception
        while ($x.InnerException) { $x = $x.InnerException }
        $x.Message
    }
    function StatusOf($err) {
        $x = $err.Exception
        while ($x) {
            if ($x -is [Net.WebException] -and $x.Response) { return [int]$x.Response.StatusCode }
            $x = $x.InnerException
        }
        return 0
    }

    # -- Install -------------------------------------------------------------

    Write-Host ''
    Write-Host "  $(Blend 0)$gMark$reset $bold$(Gradient 'SpinUI') ${dim}installer$reset"
    Write-Host ''

    $tmp = Join-Path ([IO.Path]::GetTempPath()) ('spinui-install-' + [guid]::NewGuid().ToString('N'))
    $failed = $null
    try {
        if ($live) { Write-Host -NoNewline "$e[?25l" } # hide the cursor while drawing

        $arch = $env:PROCESSOR_ARCHITECTURE
        try { $arch = [System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture.ToString() } catch { }
        # Windows on ARM also runs x64 programs, so it can fall back to the x64
        # build when a release has no ARM one.
        switch -Regex ($arch) {
            '^(Arm64|ARM64)$' { $platforms = @('windows_arm64', 'windows_amd64') }
            '^(X64|AMD64)$' { $platforms = @('windows_amd64') }
            default { Fail "There is no SpinUI build for $arch Windows." }
        }
        New-Item -ItemType Directory -Path $tmp | Out-Null

        $looking = 'Looking for the latest SpinUI'
        Busy $looking
        $sumsPath = Join-Path $tmp 'checksums.txt'
        try { [void](Save "$base/checksums.txt" $sumsPath -Spin $looking) }
        catch {
            if ((StatusOf $_) -eq 404) { Fail 'There is no SpinUI release to download yet.' }
            Fail "Couldn't reach GitHub to download SpinUI.", (Reason $_), 'Check your connection, then run the installer again.'
        }
        $sums = Get-Content $sumsPath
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
        if (-not $zipName) { Fail "The latest release has no build for $arch Windows." }
        $what = 'x64'
        if ($zipName -eq 'spinui_windows_arm64.zip') { $what = 'ARM64' }
        elseif ($platforms[0] -eq 'windows_arm64') { $what = 'x64, emulated on ARM64' }
        $tag = Tag "$base/checksums.txt"
        $found = 'Found SpinUI '
        if ($tag) { $found += "$bold$tag$reset " }
        Ok "${found}for Windows$sep$what"

        $zipPath = Join-Path $tmp $zipName
        if (-not $live) { Note "Downloading $zipName" }
        $took = [Diagnostics.Stopwatch]::StartNew()
        try { $bytes = Save "$base/$zipName" $zipPath -Bar }
        catch { Fail "The download didn't finish.", (Reason $_), 'Check your connection, then run the installer again.' }
        Ok "Downloaded $(Size $bytes) in $(Secs $took.Elapsed.TotalSeconds)"

        $got = (Get-FileHash -Algorithm SHA256 -Path $zipPath).Hash.ToLower()
        if ($got -ne $want) {
            Fail "$zipName does not match the SHA-256 published with the release, so it was not installed."
        }
        Ok "Checksum verified$dim${sep}SHA-256 $($got.Substring(0, 8))$gMore$($got.Substring(56))$reset"

        $unpacked = Join-Path $tmp 'unpacked'
        Expand-Archive -Path $zipPath -DestinationPath $unpacked
        $exe = Join-Path $unpacked 'spinui.exe'
        if (-not (Test-Path $exe)) { Fail "$zipName has no spinui.exe." }
        $version = (& $exe version | Out-String).Trim() -replace '^spinui\s+', ''
        if ($LASTEXITCODE -ne 0) { Fail 'The downloaded spinui.exe does not run on this PC.' }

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
        Ok "Installed SpinUI $bold$version$reset at $(Short $target)"

        # Add the folder to the user's PATH, keeping %VARIABLES% in existing
        # entries unexpanded (reading and writing the registry value directly).
        $key = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey('Environment', $true)
        try {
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
                Ok "Added $(Short $dir) to your PATH$dim${sep}here and in new terminals$reset"
            }
        }
        finally { $key.Close() }
    }
    catch { $failed = $_ }
    finally {
        if ($live) { Write-Host -NoNewline "$e[?25h" }
        Remove-Item -Recurse -Force -Path $tmp -ErrorAction SilentlyContinue
    }

    if ($failed) {
        $lines = @(([string]$failed.Exception.Message) -split "`n")
        Write-Host -NoNewline $clear
        Write-Host ''
        Write-Host "  $red$gNo$reset $($lines[0])"
        foreach ($line in ($lines | Select-Object -Skip 1)) {
            if ($line) { Write-Host "    $dim$line$reset" }
        }
        Write-Host ''
        # Not exit: under `irm | iex`, that would close the PowerShell window.
        $global:LASTEXITCODE = 1
        return
    }

    # The wordmark, drawn by the new spinui itself. Releases before v0.2.3
    # print just their version for `version --banner`, so check first.
    if ($live) {
        try {
            if ((& $target version --banner | Out-String) -match '^SpinUI ') {
                # Start-Process hands it the console itself, so it draws in colour.
                Start-Process -FilePath $target -ArgumentList 'version', '--banner' -NoNewWindow -Wait
            }
        }
        catch { }
    }

    $first = Get-Command spinui -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
    if ($first -and $first.Path -ne $target) {
        Write-Host ''
        Write-Host "  $(Blend 0)!$reset Another spinui, $($first.Path), comes first on your PATH."
        Write-Host "    Remove it, or move $(Short $dir) ahead of it."
    }

    Write-Host ''
    Write-Host "  ${bold}Next$reset"
    Write-Host ('    ' + (Blend 0) + 'spinui setup'.PadRight(15) + $reset + ' add an API key, or pick a local model')
    Write-Host ('    ' + (Blend 0.5) + 'spinui'.PadRight(15) + $reset + " chat with the agent about the folder you're in")
    Write-Host ('    ' + (Blend 1) + 'spinui open .'.PadRight(15) + $reset + ' open the folder in the browser IDE')
    Write-Host ''
    Write-Host "  ${dim}Ready in $(Secs $clock.Elapsed.TotalSeconds).$reset"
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
