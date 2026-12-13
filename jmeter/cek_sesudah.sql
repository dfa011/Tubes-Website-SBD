USE toko_fake;
-- transaksi yang masuk selama uji
SELECT COUNT(*) AS transaksi_baru, SUM(quantity) AS barang_terjual, SUM(total_price) AS total
FROM transactions WHERE transaction_id > (SELECT max_id FROM tes_awal);

-- semua angka di bawah ini harus 0
SELECT
 (SELECT COUNT(*) FROM products WHERE stock < 0) AS stok_negatif,
 (SELECT COUNT(*) FROM tes_stok_awal a
    JOIN products p ON p.product_id = a.product_id
    LEFT JOIN (SELECT product_id, SUM(quantity) AS q FROM transactions
               WHERE transaction_id > (SELECT max_id FROM tes_awal)
               GROUP BY product_id) t ON t.product_id = a.product_id
   WHERE CAST(a.stock AS SIGNED) - CAST(p.stock AS SIGNED) <> COALESCE(t.q, 0)) AS stok_tidak_cocok,
 (SELECT COUNT(*) FROM transactions
   WHERE transaction_id > (SELECT max_id FROM tes_awal)
     AND total_price <> quantity * unit_price) AS total_salah,
 (SELECT COUNT(*) FROM transactions t LEFT JOIN payments y ON y.transaction_id = t.transaction_id
   WHERE t.transaction_id > (SELECT max_id FROM tes_awal) AND y.payment_id IS NULL) AS tanpa_pembayaran;
