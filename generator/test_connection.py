
import mysql.connector

try:
    db = mysql.connector.connect(
        host="localhost",
        port=3306,
        user="root",
        password="Pare123",
        database="toko_fake"
    )

    if db.is_connected():
        print("Koneksi MySQL berhasil!")

        cursor = db.cursor()
        cursor.execute("SELECT VERSION()")
        print("MySQL Version:", cursor.fetchone()[0])

        cursor.execute("SHOW TABLES")
        print("Daftar tabel:")

        for table in cursor.fetchall():
            print("-", table[0])

        cursor.close()
        db.close()

except mysql.connector.Error as err:
    print("Koneksi gagal:", err)
