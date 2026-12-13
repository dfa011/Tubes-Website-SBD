-- Jalankan sekali sebelum uji
SET GLOBAL slow_query_log = 'ON';
SET GLOBAL long_query_time = 1;
SHOW VARIABLES WHERE Variable_name IN ('version','max_connections','slow_query_log_file','innodb_buffer_pool_size');
