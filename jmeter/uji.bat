@echo off
rem  Cara pakai:  uji.bat load     atau     uji.bat stress
rem  Sesuaikan dua baris berikut dengan lokasi di laptopmu
set JMETER=E:\apache-jmeter-5.6.3\bin\jmeter.bat
set MYSQL=C:\Program Files\MySQL\MySQL Server 8.0\bin\mysql.exe

cd /d "%~dp0"
if "%1"=="load" goto load
if "%1"=="stress" goto stress
echo Ketik: uji.bat load   atau   uji.bat stress
exit /b 1

:load
set /p MYSQL_PWD=Password root MySQL: 
call :jalan load 25 300
goto selesai

:stress
set /p MYSQL_PWD=Password root MySQL: 
for %%U in (10 25 50 100 200) do call :jalan stress_%%U %%U 150
goto selesai

:jalan
echo ===== %1 : %2 pengguna, %3 detik =====
if not exist hasil mkdir hasil
if exist hasil\%1.jtl del hasil\%1.jtl
if exist hasil\laporan_%1 rmdir /s /q hasil\laporan_%1
"%MYSQL%" -u root -e "FLUSH STATUS"
call "%JMETER%" -n -t rencana.jmx -l hasil\%1.jtl -e -o hasil\laporan_%1 -Jusers=%2 -Jduration=%3 -Jrampup=30
"%MYSQL%" -u root -e "SHOW GLOBAL STATUS WHERE Variable_name IN ('Threads_connected','Max_used_connections','Innodb_row_lock_waits','Slow_queries')" > hasil\mysql_%1.txt
type hasil\mysql_%1.txt
exit /b 0

:selesai
set MYSQL_PWD=
echo Selesai. Jalankan: python rekap.py
