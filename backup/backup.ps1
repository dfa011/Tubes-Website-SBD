# Pakai:  .\backup.ps1 full     atau   .\backup.ps1 binlog
param([ValidateSet("full", "binlog")][string]$Jenis = "full")
$ErrorActionPreference = "Stop"

# --- sesuaikan dengan laptopmu ---
$MysqlBin = "C:\Program Files\MySQL\MySQL Server 8.0\bin"
$Utama    = "C:\backup_toko_fake"                                        # disk laptop
$Tambahan = @("G:\My Drive\backup_toko_fake")     # flashdisk, Google Drive
$SimpanHari = 14
# ---------------------------------

$folderFull   = Join-Path $Utama "full"
$folderBinlog = Join-Path $Utama "binlog"
New-Item -ItemType Directory -Force $folderFull, $folderBinlog | Out-Null
$jam = [Diagnostics.Stopwatch]::StartNew()

if ($Jenis -eq "full") {
    $file = Join-Path $folderFull ("full_{0}.sql" -f (Get-Date -Format "yyyyMMdd_HHmmss"))
    & "$MysqlBin\mysqldump.exe" --login-path=backup --single-transaction --routines --triggers `
        --flush-logs --source-data=2 "--result-file=$file" --databases toko_fake
    if ($LASTEXITCODE -ne 0) { throw "mysqldump gagal" }
    "Full backup : $file"
    "Ukuran      : {0:N2} MB" -f ((Get-Item $file).Length / 1MB)
}
else {
    # tutup binlog aktif, lalu salin semua binlog yang sudah tertutup
    & "$MysqlBin\mysql.exe" --login-path=backup -e "FLUSH BINARY LOGS"
    if ($LASTEXITCODE -ne 0) { throw "FLUSH gagal" }
    $daftar = @(& "$MysqlBin\mysql.exe" --login-path=backup -N -B -e "SHOW BINARY LOGS")
    foreach ($baris in ($daftar | Select-Object -SkipLast 1)) {
        $nama, $ukuran = ($baris -split "`t")[0, 1]
        $tujuan = Join-Path $folderBinlog $nama
        if ((Test-Path $tujuan) -and (Get-Item $tujuan).Length -eq [long]$ukuran) { continue }
        & "$MysqlBin\mysqlbinlog.exe" --login-path=backup --read-from-remote-server --raw `
            "--result-file=$folderBinlog\" $nama
        if ($LASTEXITCODE -ne 0) { throw "Gagal menyalin $nama" }
        "Binlog disalin: $nama"
    }
}

# rotasi: hapus backup yang lebih lama dari $SimpanHari hari
$batas = (Get-Date).AddDays(-$SimpanHari)
Get-ChildItem $folderFull, $folderBinlog -File | Where-Object LastWriteTime -lt $batas | Remove-Item

# salin ke media lain, dilewati kalau medianya tidak terpasang
foreach ($t in $Tambahan) {
    if (-not (Test-Path (Split-Path $t -Parent))) { Write-Warning "Lewati $t, tidak tersedia"; continue }
    foreach ($sub in "full", "binlog") {
        $ke = Join-Path $t $sub
        New-Item -ItemType Directory -Force $ke | Out-Null
        foreach ($f in Get-ChildItem (Join-Path $Utama $sub) -File) {
            $salinan = Join-Path $ke $f.Name
            if (-not (Test-Path $salinan) -or (Get-Item $salinan).Length -ne $f.Length) {
                Copy-Item $f.FullName $salinan
            }
        }
        Get-ChildItem $ke -File | Where-Object LastWriteTime -lt $batas | Remove-Item
    }
}
"Selesai dalam {0:N1} detik" -f $jam.Elapsed.TotalSeconds
