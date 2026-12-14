USE toko_fake;
SELECT 'users' AS tabel, COUNT(*) AS jumlah FROM users
UNION ALL SELECT 'products', COUNT(*) FROM products
UNION ALL SELECT 'transactions', COUNT(*) FROM transactions
UNION ALL SELECT 'payments', COUNT(*) FROM payments;
CHECKSUM TABLE users, products, transactions, payments;
