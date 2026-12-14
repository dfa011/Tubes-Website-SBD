# Daftarkan jadwal ke Task Scheduler, jalankan sekali dari folder ini.
$skrip = Join-Path $PSScriptRoot "backup.ps1"
$atur = New-ScheduledTaskSettingsSet -StartWhenAvailable -AllowStartIfOnBatteries

function Daftar($nama, $jenis, $pemicu) {
    $aksi = New-ScheduledTaskAction -Execute "powershell.exe" `
        -Argument "-NoProfile -ExecutionPolicy Bypass -File `"$skrip`" $jenis"
    Register-ScheduledTask -TaskName $nama -Action $aksi -Trigger $pemicu -Settings $atur -Force
}

Daftar "TokoFake Full" "full" (New-ScheduledTaskTrigger -Weekly -DaysOfWeek Sunday -At "01:00")
Daftar "TokoFake Binlog" "binlog" (New-ScheduledTaskTrigger -Once -At (Get-Date).Date `
    -RepetitionInterval (New-TimeSpan -Minutes 15) -RepetitionDuration (New-TimeSpan -Days 3650))
