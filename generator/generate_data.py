from datetime import datetime, timedelta
import mysql.connector
from faker import Faker
import random
import time
import hashlib
import secrets

# ==============================
# KONFIGURASI
# ==============================

fake = Faker("id_ID")

DB_CONFIG = {
    "host": "localhost",
    "port": 3306,
    "user": "root",
    "password": "Pare123",
    "database": "toko_fake"
}

# Target jumlah data
TOTAL_USERS = 10_000
TOTAL_PRODUCTS = 10_000
TOTAL_TRANSACTIONS = 1_000_000
TOTAL_PAYMENTS = 50_000

BATCH_SIZE = 5_000


# ==============================
# KONEKSI DATABASE
# ==============================

def connect_database():
    try:
        db = mysql.connector.connect(**DB_CONFIG)

        if db.is_connected():
            print("Koneksi MySQL berhasil!")
            return db

    except mysql.connector.Error as err:
        print("Koneksi gagal:", err)
        return None


# ==============================
# PEMERIKSAAN DATA
# ==============================

def check_empty_tables(db):
    cursor = db.cursor()

    tables = ["users", "products", "transactions", "payments"]

    for table in tables:
        cursor.execute(f"SELECT COUNT(*) FROM {table}")
        total = cursor.fetchone()[0]

        print(f"{table}: {total:,} data")

        if total > 0:
            print("\nPERINGATAN: Database sudah berisi data.")
            print("Generator dihentikan untuk mencegah duplikasi.")
            cursor.close()
            return False

    cursor.close()
    return True



def check_table_empty(db, table):
    cursor = db.cursor()
    cursor.execute(f"SELECT COUNT(*) FROM `{table}`")
    total = cursor.fetchone()[0]
    cursor.close()

    if total > 0:
        print(f"\nTabel {table} sudah berisi {total:,} data.")
        print("Generator dihentikan untuk mencegah duplikasi.")
        return False

    return True




def generate_users(db):
    cursor = db.cursor()

    query = """
        INSERT INTO users
        (name, email, password_hash, role, gender, age, city, phone, created_at)
        VALUES (%s, %s, %s, %s, %s, %s, %s, %s, %s)
    """

    batch = []

    print("\nMulai membuat 10.000 users...")

    for i in range(1, TOTAL_USERS + 1):
        name = fake.name()
        email = fake.unique.email()

        # Hash password menggunakan PBKDF2
        password = "Password123!"
        salt = secrets.token_hex(16)

        password_hash = hashlib.pbkdf2_hmac(
            "sha256",
            password.encode("utf-8"),
            salt.encode("utf-8"),
            120000
        ).hex()

        stored_hash = f"pbkdf2_sha256$120000${salt}${password_hash}"

        # Distribusi role pengguna
        role = random.choices(
            ["admin", "operator", "pelanggan"],
            weights=[1, 4, 95],
            k=1
        )[0]

        gender = random.choice(["L", "P"])
        age = random.randint(17, 60)
        city = fake.city()

        # Kolom phone bertipe VARBINARY
        phone = fake.phone_number().encode("utf-8")

        created_at = fake.date_time_between(
            start_date="-3y",
            end_date="now"
        )

        batch.append((
            name,
            email,
            stored_hash,
            role,
            gender,
            age,
            city,
            phone,
            created_at
        ))

        # Insert setiap 5.000 data
        if len(batch) >= BATCH_SIZE:
            cursor.executemany(query, batch)
            db.commit()

            print(f"Users berhasil dibuat: {i:,}")
            batch.clear()

    # Memasukkan sisa data
    if batch:
        cursor.executemany(query, batch)
        db.commit()

    cursor.close()

    print(f"Total users berhasil dibuat: {TOTAL_USERS:,}")




def generate_products(db):
    cursor = db.cursor()

    query = """
        INSERT INTO products
        (product_name, category, brand, price, stock, rating, created_at)
        VALUES (%s, %s, %s, %s, %s, %s, %s)
    """

    # Kategori dengan distribusi tidak seragam
    categories = {
        "Elektronik": {
            "weight": 35,
            "products": ["Headphone", "Speaker", "Keyboard", "Mouse", "Monitor"],
            "brands": ["Samsung", "Sony", "Logitech", "Xiaomi", "Anker"],
            "brand_weights": [20, 20, 30, 20, 10],
            "price_range": (75000, 3500000)
        },
        "Aksesoris": {
            "weight": 30,
            "products": ["Kabel", "Charger", "Adaptor", "Holder", "Case"],
            "brands": ["Baseus", "Anker", "Xiaomi", "Robot", "Vivan"],
            "brand_weights": [25, 20, 25, 15, 15],
            "price_range": (15000, 500000)
        },
        "Komputer": {
            "weight": 18,
            "products": ["SSD", "RAM", "Processor", "Motherboard", "Cooling Fan"],
            "brands": ["Kingston", "Asus", "Acer", "Lenovo", "Samsung"],
            "brand_weights": [25, 25, 15, 15, 20],
            "price_range": (100000, 5000000)
        },
        "Peralatan Rumah": {
            "weight": 10,
            "products": ["Lampu", "Kipas", "Stop Kontak", "Senter"],
            "brands": ["Philips", "Xiaomi", "Panasonic", "Miyako"],
            "brand_weights": [35, 25, 25, 15],
            "price_range": (20000, 1500000)
        },
        "Gaming": {
            "weight": 7,
            "products": ["Gamepad", "Mousepad", "Headset", "Controller"],
            "brands": ["Razer", "Logitech", "Asus", "Fantech"],
            "brand_weights": [30, 30, 20, 20],
            "price_range": (50000, 2500000)
        }
    }

    category_names = list(categories.keys())
    category_weights = [
        categories[name]["weight"] for name in category_names
    ]

    batch = []

    print("\nMulai membuat 10.000 products...")

    for i in range(1, TOTAL_PRODUCTS + 1):

        # Memilih kategori berdasarkan bobot
        category = random.choices(
            category_names,
            weights=category_weights,
            k=1
        )[0]

        config = categories[category]

        # Memilih jenis produk dan brand
        product_type = random.choice(config["products"])

        brand = random.choices(
            config["brands"],
            weights=config["brand_weights"],
            k=1
        )[0]

        # Nama produk
        model = fake.bothify(text="??-###").upper()
        product_name = f"{brand} {product_type} {model}"

        # Harga produk menggunakan distribusi miring:
        # Lebih banyak produk murah dan menengah
        min_price, max_price = config["price_range"]

        price_ratio = random.betavariate(2, 5)

        price = int(
            min_price + price_ratio * (max_price - min_price)
        )

        # Stok tidak seragam
        stock = random.choices(
            [0, random.randint(1, 10),
             random.randint(11, 50),
             random.randint(51, 150),
             random.randint(151, 300)],
            weights=[5, 20, 40, 25, 10],
            k=1
        )[0]

        # Rating lebih banyak di sekitar 4
        rating = round(
            random.triangular(2.5, 5.0, 4.3),
            1
        )

        # Produk baru lebih banyak daripada produk lama
        if random.random() < 0.70:
            created_at = fake.date_time_between(
                start_date="-1y",
                end_date="now"
            )
        else:
            created_at = fake.date_time_between(
                start_date="-3y",
                end_date="-1y"
            )

        batch.append((
            product_name,
            category,
            brand,
            price,
            stock,
            rating,
            created_at
        ))

        # Insert per batch
        if len(batch) >= BATCH_SIZE:
            cursor.executemany(query, batch)
            db.commit()

            print(f"Products berhasil dibuat: {i:,}")
            batch.clear()

    # Insert sisa data
    if batch:
        cursor.executemany(query, batch)
        db.commit()

    cursor.close()

    print(f"Total products berhasil dibuat: {TOTAL_PRODUCTS:,}")



def generate_transactions(db):
    cursor = db.cursor()

    query = """
        INSERT INTO transactions
        (user_id, product_id, quantity, unit_price,
         total_price, status, transaction_date)
        VALUES (%s, %s, %s, %s, %s, %s, %s)
    """

    print("\nMemuat data users dan products...")

    # Hanya pelanggan yang boleh melakukan transaksi
    cursor.execute("""
        SELECT user_id
        FROM users
        WHERE role = 'pelanggan'
    """)
    user_ids = [row[0] for row in cursor.fetchall()]

    # Mengambil ID produk dan harga aslinya
    cursor.execute("""
        SELECT product_id, price
        FROM products
    """)
    products = cursor.fetchall()

    if not user_ids or not products:
        raise ValueError("Data users atau products belum tersedia.")

    product_ids = [row[0] for row in products]
    product_prices = {row[0]: row[1] for row in products}

    # Bobot popularitas berbeda untuk setiap pengguna
    user_weights = [
        random.lognormvariate(0, 1)
        for _ in user_ids
    ]

    # Bobot popularitas berbeda untuk setiap produk
    product_weights = [
        random.lognormvariate(0, 0.9)
        for _ in product_ids
    ]

    print(f"Jumlah pelanggan: {len(user_ids):,}")
    print(f"Jumlah produk: {len(product_ids):,}")

    # Distribusi status transaksi
    statuses = ["pending", "paid", "shipped", "cancelled"]
    status_weights = [12, 55, 28, 5]

    # Distribusi jumlah barang
    quantities = [1, 2, 3, 4, 5, 10]
    quantity_weights = [55, 25, 12, 5, 2, 1]

    # Distribusi tanggal: lebih banyak transaksi terbaru
    end_date = datetime.now()
    start_date = end_date - timedelta(days=1095)
    total_seconds = int((end_date - start_date).total_seconds())

    batch = []

    print("\nMulai membuat 1.000.000 transactions...")

    for i in range(1, TOTAL_TRANSACTIONS + 1):

        # Pilih pelanggan dan produk berdasarkan popularitas
        user_id = random.choices(
            user_ids,
            weights=user_weights,
            k=1
        )[0]

        product_id = random.choices(
            product_ids,
            weights=product_weights,
            k=1
        )[0]

        # Ambil harga produk dari tabel products
        unit_price = product_prices[product_id]

        # Jumlah pembelian tidak seragam
        quantity = random.choices(
            quantities,
            weights=quantity_weights,
            k=1
        )[0]

        total_price = quantity * unit_price

        # Status transaksi tidak seragam
        status = random.choices(
            statuses,
            weights=status_weights,
            k=1
        )[0]

        # Tanggal transaksi lebih banyak pada periode terbaru
        date_ratio = random.betavariate(2.5, 1.2)

        transaction_date = start_date + timedelta(
            seconds=int(date_ratio * total_seconds)
        )

        batch.append((
            user_id,
            product_id,
            quantity,
            unit_price,
            total_price,
            status,
            transaction_date
        ))

        # Insert setiap 5.000 baris
        if len(batch) >= BATCH_SIZE:
            cursor.executemany(query, batch)
            db.commit()

            print(f"Transactions berhasil dibuat: {i:,}")
            batch.clear()

    # Memasukkan sisa data
    if batch:
        cursor.executemany(query, batch)
        db.commit()

    cursor.close()

    print(
        f"Total transactions berhasil dibuat: "
        f"{TOTAL_TRANSACTIONS:,}"
    )




def generate_payments(db):
    cursor = db.cursor()

    query = """
        INSERT INTO payments
        (transaction_id, payment_method, amount, paid_at)
        VALUES (%s, %s, %s, %s)
    """

    print("\nMemuat transaksi yang sudah dibayar...")

    # Hanya transaksi paid dan shipped
    cursor.execute("""
        SELECT transaction_id, total_price, transaction_date
        FROM transactions
        WHERE status IN ('paid', 'shipped')
    """)

    eligible_transactions = cursor.fetchall()

    if len(eligible_transactions) < TOTAL_PAYMENTS:
        raise ValueError(
            f"Transaksi yang memenuhi syarat hanya "
            f"{len(eligible_transactions):,}. "
            f"Dibutuhkan {TOTAL_PAYMENTS:,}."
        )

    # Pilih 50.000 transaksi secara acak tanpa duplikasi
    selected_transactions = random.sample(
        eligible_transactions,
        TOTAL_PAYMENTS
    )

    payment_methods = [
        "transfer_bank",
        "e_wallet",
        "virtual_account",
        "kartu_kredit",
        "qris"
    ]

    method_weights = [30, 30, 15, 10, 15]

    batch = []

    print(
        f"Transaksi yang memenuhi syarat: "
        f"{len(eligible_transactions):,}"
    )
    print("\nMulai membuat 50.000 payments...")

    for i, trx in enumerate(selected_transactions, start=1):

        transaction_id, total_price, transaction_date = trx

        payment_method = random.choices(
            payment_methods,
            weights=method_weights,
            k=1
        )[0]

        # Pembayaran dilakukan setelah transaksi dibuat
        payment_delay = random.choices(
            [0, 1, 2, 3, 5, 7],
            weights=[20, 30, 20, 15, 10, 5],
            k=1
        )[0]

        paid_at = transaction_date + timedelta(
            days=payment_delay,
            seconds=random.randint(0, 86399)
        )

        # Pastikan tanggal pembayaran tidak melebihi waktu sekarang
        if paid_at > datetime.now():
            paid_at = datetime.now()

        batch.append((
            transaction_id,
            payment_method,
            total_price,
            paid_at
        ))

        if len(batch) >= BATCH_SIZE:
            cursor.executemany(query, batch)
            db.commit()

            print(f"Payments berhasil dibuat: {i:,}")
            batch.clear()

    if batch:
        cursor.executemany(query, batch)
        db.commit()

    cursor.close()

    print(f"Total payments berhasil dibuat: {TOTAL_PAYMENTS:,}")

# ==============================
# PROGRAM UTAMA
# ==============================



def main():
    start_time = time.time()

    print("=== GENERATOR DATA TOKO_FAKE ===")

    db = connect_database()

    if db is None:
        return

    if not check_table_empty(db, "payments"):
        db.close()
        return

    print("\nDatabase siap diisi.")

    try:
        generate_payments(db)

    except Exception as err:
        db.rollback()
        print("\nTerjadi kesalahan:", err)
        raise

    finally:
        db.close()

    elapsed = time.time() - start_time

    print(f"\nWaktu pembuatan payments: {elapsed:.2f} detik")


if __name__ == "__main__":
    main()

