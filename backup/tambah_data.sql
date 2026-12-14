USE toko_fake;
SET @waktu = NOW();
START TRANSACTION;
INSERT INTO transactions (user_id, product_id, quantity, unit_price, total_price, status, transaction_date)
SELECT 100, product_id, 1, price, price, 'paid', @waktu FROM products ORDER BY product_id LIMIT 500;
INSERT INTO payments (transaction_id, payment_method, amount)
SELECT t.transaction_id, 'qris', t.total_price
FROM transactions t LEFT JOIN payments p USING (transaction_id)
WHERE t.user_id = 100 AND t.transaction_date = @waktu AND p.payment_id IS NULL;
COMMIT;
