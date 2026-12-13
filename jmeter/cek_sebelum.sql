USE toko_fake;
DROP TABLE IF EXISTS tes_stok_awal, tes_awal;
CREATE TABLE tes_stok_awal AS SELECT product_id, stock FROM products;
CREATE TABLE tes_awal AS SELECT MAX(transaction_id) AS max_id FROM transactions;
