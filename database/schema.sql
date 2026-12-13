CREATE DATABASE  toko_fake CHARACTER SET utf8mb4;
USE toko_fake;


CREATE TABLE users (
  user_id       INT AUTO_INCREMENT PRIMARY KEY,
  name          VARCHAR(100) NOT NULL,
  email         VARCHAR(150) NOT NULL,
  password_hash VARCHAR(255) NOT NULL,          
  role          VARCHAR(20)  NOT NULL DEFAULT 'pelanggan',
  gender        VARCHAR(10),
  age           TINYINT UNSIGNED,
  city          VARCHAR(50),
  phone         VARBINARY(255),                
  created_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  CONSTRAINT uq_email UNIQUE (email),
  CONSTRAINT chk_role CHECK (role IN ('admin','operator','pelanggan')),
  INDEX idx_users_city (city),
  INDEX idx_users_age (age)
) ENGINE=InnoDB;


CREATE TABLE products (
  product_id   INT AUTO_INCREMENT PRIMARY KEY,
  product_name VARCHAR(150) NOT NULL,
  category     VARCHAR(50),
  brand        VARCHAR(50),
  price        INT UNSIGNED NOT NULL,
  stock        INT UNSIGNED NOT NULL,        
  rating       DECIMAL(2,1),
  created_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  CONSTRAINT chk_rating CHECK (rating BETWEEN 0 AND 5),
  INDEX idx_category (category),
  INDEX idx_brand (brand),
  INDEX idx_products_price (price)
) ENGINE=InnoDB;


CREATE TABLE transactions (
  transaction_id   INT AUTO_INCREMENT PRIMARY KEY,
  user_id          INT NOT NULL,
  product_id       INT NOT NULL,
  quantity         INT UNSIGNED NOT NULL,
  unit_price       INT UNSIGNED NOT NULL,
  total_price      BIGINT UNSIGNED NOT NULL,
  status           VARCHAR(20) NOT NULL DEFAULT 'pending',
  transaction_date DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  CONSTRAINT fk_trx_user FOREIGN KEY (user_id) REFERENCES users(user_id),
  CONSTRAINT fk_trx_product FOREIGN KEY (product_id) REFERENCES products(product_id),
  CONSTRAINT chk_qty CHECK (quantity > 0),
  CONSTRAINT chk_total CHECK (total_price = quantity * unit_price),
  CONSTRAINT chk_status CHECK (status IN ('pending','paid','shipped','cancelled')),
  INDEX idx_user (user_id),
  INDEX idx_product (product_id),
  INDEX idx_status (status),
  INDEX idx_date (transaction_date)
) ENGINE=InnoDB;


CREATE TABLE payments (
  payment_id     INT AUTO_INCREMENT PRIMARY KEY,
  transaction_id INT NOT NULL,
  payment_method VARCHAR(30) NOT NULL,
  amount         BIGINT UNSIGNED NOT NULL,
  paid_at        DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  CONSTRAINT uq_payment_trx UNIQUE (transaction_id),
  CONSTRAINT fk_pay_trx FOREIGN KEY (transaction_id) REFERENCES transactions(transaction_id)
) ENGINE=InnoDB;
