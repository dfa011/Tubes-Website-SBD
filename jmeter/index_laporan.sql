USE toko_fake;
CREATE INDEX idx_laporan ON transactions (status, product_id, quantity, total_price);
