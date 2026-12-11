<#
e2e-windows.ps1 restores a Windows system disk with the rescue ISO on a Windows host
with QEMU and the Windows hypervisor, then starts the restored disk on its own.

  e2e-windows.ps1 -Iso <rescue iso> -Work <folder> -Tools <folder> (-Source <disk> | -Repo <folder>)

-Source is a disk file of a Windows guest, which QEMU reads but never changes. It is
backed up into a repository first, as the desktop app does. -Repo names a repository
that already holds a Windows image, such as one the desktop app made of its own
system disk. -Tools holds restic.exe, rest-server.exe and, with -Source, the backup
test built with "go test -c -tags rescuee2e ./internal/rescue/". The restored disk
counts as started once its SSH server answers, so the guest needs OpenSSH.
#>
param(
    [Parameter(Mandatory)] [string]$Iso,
    [Parameter(Mandatory)] [string]$Work,
    [Parameter(Mandatory)] [string]$Tools,
    [string]$Source,
    [string]$Repo,
    [string]$Password = 'e2e-rescue-password',
    # Asked for by a restored disk whose system volume BitLocker locks with a password.
    [string]$BitLockerPassword,
    [int]$Base = 18700
)
$ErrorActionPreference = 'Stop'
if ((-not $Source) -eq (-not $Repo)) { throw 'name either -Source or -Repo' }

$Qemu = 'C:\Program Files\qemu'
$Iso = (Resolve-Path $Iso).Path
$Tools = (Resolve-Path $Tools).Path
New-Item -ItemType Directory -Force $Work | Out-Null
$Work = (Resolve-Path $Work).Path
Set-Location $Work
$env:PATH = "$Tools;$env:PATH"
$monitor = $Base + 99

function Wait-For([string]$file, [string]$pattern, [int]$minutes) {
    $deadline = (Get-Date).AddMinutes($minutes)
    while ((Get-Date) -lt $deadline) {
        if ((Test-Path $file) -and (Select-String -Path $file -Pattern $pattern -Quiet)) { return }
        Start-Sleep -Seconds 5
    }
    if (Test-Path $file) { Get-Content $file -Tail 60 }
    throw "$file never showed `"$pattern`""
}

function Send-Monitor([string]$command) {
    $client = [Net.Sockets.TcpClient]::new('127.0.0.1', $monitor)
    try {
        $writer = [IO.StreamWriter]::new($client.GetStream())
        $writer.AutoFlush = $true
        $writer.WriteLine($command)
        Start-Sleep -Milliseconds 300
    } finally { $client.Dispose() }
}

function Test-Monitor {
    try { [Net.Sockets.TcpClient]::new('127.0.0.1', $monitor).Dispose(); $true } catch { $false }
}

# QEMU runs from a task in the signed-in session, so it keeps the hypervisor and
# outlives the SSH session that started this script.
function Start-Qemu([string]$name, [string[]]$qemuArgs) {
    $vars = Join-Path $Work "$name-vars.fd"
    Copy-Item "$Qemu\share\edk2-i386-vars.fd" $vars -Force
    # Windows 11 under WHPX needs these CPU features spelled out, and the rescue stick takes them too.
    $all = @('-accel whpx,kernel-irqchip=on', '-machine q35', '-cpu qemu64,-svm,+ssse3,+sse4.1,+sse4.2,+popcnt,+cx16', '-smp 2', '-m 6G', '-display none',
        "-monitor tcp:127.0.0.1:$monitor,server,nowait", "-serial file:$name.log",
        "-drive if=pflash,format=raw,readonly=on,file=`"$Qemu\share\edk2-x86_64-code.fd`"",
        "-drive if=pflash,format=raw,file=`"$vars`"") + $qemuArgs
    $action = New-ScheduledTaskAction -Execute 'conhost.exe' -Argument "--headless `"$Qemu\qemu-system-x86_64.exe`" $($all -join ' ')" -WorkingDirectory $Work
    $principal = New-ScheduledTaskPrincipal -UserId ([Security.Principal.WindowsIdentity]::GetCurrent().Name) -LogonType Interactive
    $settings = New-ScheduledTaskSettingsSet -ExecutionTimeLimit 0 -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries
    Register-ScheduledTask -TaskName "Rescue e2e $name" -Action $action -Principal $principal -Settings $settings -Force | Out-Null
    Start-ScheduledTask -TaskName "Rescue e2e $name"
    $deadline = (Get-Date).AddMinutes(1)
    while (-not (Test-Monitor)) {
        if ((Get-Date) -gt $deadline) { throw "QEMU did not start $name; is anyone signed in?" }
        Start-Sleep -Seconds 1
    }
}

function Stop-Qemu([string]$name) {
    if (Test-Monitor) { Send-Monitor 'quit' }
    $task = Get-ScheduledTask -TaskName "Rescue e2e $name" -ErrorAction SilentlyContinue
    if ($task) {
        while ((Get-ScheduledTask -TaskName "Rescue e2e $name").State -eq 'Running') { Start-Sleep -Seconds 1 }
        Unregister-ScheduledTask -TaskName "Rescue e2e $name" -Confirm:$false
    }
}

function Invoke-Api([string]$path, $body) {
    $call = @('-sfk', '-b', 'cookies', '-c', 'cookies', "https://127.0.0.1:$($Base + 43)$path")
    if ($null -ne $body) {
        Set-Content -Path body.json -Value ($body | ConvertTo-Json -Compress -Depth 5) -Encoding Ascii
        $call += @('-H', 'Content-Type: application/json', '--data-binary', '@body.json')
    }
    $out = & curl.exe @call
    if ($LASTEXITCODE -ne 0) { throw "the stick did not answer $path" }
    $out | ConvertFrom-Json
}

$rest = $null
try {
    if ($Source) {
        & "$Qemu\qemu-img.exe" convert -O raw $Source source.raw
        if ($LASTEXITCODE -ne 0) { throw 'qemu-img could not read the source disk' }
        Remove-Item -Recurse -Force repos -ErrorAction SilentlyContinue
        New-Item -ItemType Directory repos | Out-Null
        $env:BV_E2E_IMAGE = Join-Path $Work 'source.raw'
        $env:BV_E2E_REPO = Join-Path $Work 'repos\e2e'
        $env:BV_E2E_PASSWORD = $Password
        # Windows PowerShell splits an unquoted -test.run at its dot.
        & "$Tools\rescue.test.exe" '-test.run=TestBackUpTheImageTheStickRestores' '-test.count=1' '-test.v' '-test.timeout=3h'
        if ($LASTEXITCODE -ne 0) { throw 'the backup of the source disk failed' }
        $size = (Get-Item source.raw).Length
        $repos = Join-Path $Work 'repos'
        $name = 'e2e'
    } else {
        $repos = Split-Path (Resolve-Path $Repo).Path
        $name = Split-Path (Resolve-Path $Repo).Path -Leaf
        $size = 0
    }
    $rest = Start-Process -PassThru -WindowStyle Hidden "$Tools\rest-server.exe" -ArgumentList '--listen', "127.0.0.1:$($Base + 80)", '--no-auth', '--path', "`"$repos`""

    # The target is bigger than any Windows test disk, so the restore can grow it.
    & "$Qemu\qemu-img.exe" create -f qcow2 target.qcow2 128G | Out-Null
    Remove-Item rescue.log, cookies -ErrorAction SilentlyContinue
    Start-Qemu 'rescue' @(
        "-drive file=`"$Iso`",media=cdrom,readonly=on", '-vga none',
        '-drive file=target.qcow2,if=none,format=qcow2,id=target', '-device virtio-blk-pci,drive=target,serial=E2ETARGET',
        "-netdev user,id=net0,hostfwd=tcp:127.0.0.1:$($Base + 43)-:443", '-device virtio-net-pci,netdev=net0')
    Wait-For rescue.log 'enter the PIN [0-9]' 10
    $pin = ([regex]::Matches((Get-Content rescue.log -Raw), 'enter the PIN ([0-9]{6})') | Select-Object -Last 1).Groups[1].Value
    if (-not (Invoke-Api /api/rescue/pin @{ pin = $pin }).ok) { throw 'the stick refused its own PIN' }

    $found = Invoke-Api /api/rescue/find @{ way = 'rest'; url = "rest:http://10.0.2.2:$($Base + 80)/$name/"; password = $Password }
    if (-not $found.ok) { throw "the stick did not open the repository: $($found | ConvertTo-Json -Depth 5)" }
    $image = $found.computers[0].images[0]
    $source = ($image.disks | Sort-Object bytes -Descending)[0].id
    $target = (Invoke-Api /api/rescue/disks).disks | Where-Object serial -EQ 'E2ETARGET'
    $typed = if ($target.model) { $target.model } else { 'vda' }
    $ask = @{ image = $image.id; source = $source; target = $target.id; grow = $true }
    Invoke-Api /api/disks/restore/plan $ask | ConvertTo-Json -Depth 5
    $ask.typed = $typed
    $job = Invoke-Api /api/disks/restore $ask
    if (-not $job.ok) { throw "the restore did not start: $($job | ConvertTo-Json -Depth 5)" }
    $deadline = (Get-Date).AddHours(2)
    do {
        Start-Sleep -Seconds 10
        $state = (Invoke-Api "/api/disks/restore/$($job.job.id)").job
        if ($state.phase -eq 'failed') { throw "the restore failed: $($state | ConvertTo-Json -Depth 5)" }
        if ((Get-Date) -gt $deadline) { throw 'the restore did not finish within two hours' }
    } until ($state.phase -eq 'done')
    "restored $size bytes onto the target"

    # The stick opens the image's Windows volume through NBD and lists its Windows folder.
    $files = "/api/disks/images/$([uri]::EscapeDataString($image.id))/files"
    $windows = $null
    foreach ($vol in (Invoke-Api $files).files.path) {
        $list = Invoke-Api "$files`?path=$([uri]::EscapeDataString($vol))"
        if ($list.files.path -contains "$vol/Windows") { $windows = $vol }
    }
    # A volume BitLocker locks stays closed to the stick, so it only counts without one.
    if ($windows) { "the stick browses $windows" }
    elseif (-not $BitLockerPassword) { throw 'the stick shows no Windows volume of the image' }

    Invoke-Api /api/rescue/power @{ reboot = $false } | Out-Null
    $deadline = (Get-Date).AddMinutes(2)
    while ((Test-Monitor) -and (Get-Date) -lt $deadline) { Start-Sleep -Seconds 2 }
    Stop-Qemu 'rescue'

    # The restored disk starts on a computer of its own, without the stick.
    Start-Qemu 'restored' @(
        '-drive file=target.qcow2,if=none,format=qcow2,id=disk', '-device ide-hd,bus=ide.0,drive=disk,bootindex=0', '-vga std',
        "-netdev user,id=net0,hostfwd=tcp:127.0.0.1:$($Base + 22)-:22", '-device e1000e,netdev=net0')
    if ($BitLockerPassword) {
        Start-Sleep -Seconds 40
        foreach ($c in $BitLockerPassword.ToCharArray()) {
            $key = switch -Regex ($c) { '[a-z0-9]' { "$c" } '[A-Z]' { "shift-$("$c".ToLower())" } default { throw "type the BitLocker password by hand: $c has no key name here" } }
            Send-Monitor "sendkey $key"
        }
        Send-Monitor 'sendkey ret'
    }
    $deadline = (Get-Date).AddMinutes(15)
    $banner = ''
    while (-not $banner.StartsWith('SSH-') -and (Get-Date) -lt $deadline) {
        Start-Sleep -Seconds 10
        try {
            $client = [Net.Sockets.TcpClient]::new('127.0.0.1', $Base + 22)
            $client.ReceiveTimeout = 5000
            $buffer = New-Object byte[] 64
            $banner = [Text.Encoding]::ASCII.GetString($buffer, 0, $client.GetStream().Read($buffer, 0, 64))
            $client.Dispose()
        } catch { $banner = '' }
    }
    if (-not $banner.StartsWith('SSH-')) {
        Send-Monitor "screendump $Work\restored.ppm"
        throw "the restored disk did not start Windows; its screen is in $Work\restored.ppm"
    }
    "the restored disk starts Windows: $($banner.Trim())"
} finally {
    Stop-Qemu 'rescue'
    Stop-Qemu 'restored'
    if ($rest -and -not $rest.HasExited) { Stop-Process -Id $rest.Id }
}
