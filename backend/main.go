package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/joho/godotenv"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/crypto/pbkdf2"
)

var (
	db       *sql.DB
	aesKey   string
	sessions = map[string]Session{}
	mu       sync.RWMutex
)

type Session struct {
	UserID int
	Role   string
	Expiry time.Time
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func jsonResponse(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func decodeJSON(r *http.Request, dst any) error {
	decoder := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	return decoder.Decode(dst)
}

func validRole(role string) bool {
	return role == "admin" || role == "operator" || role == "pelanggan"
}

func maskPhone(phone string) string {
	if phone == "" {
		return ""
	}
	if len(phone) <= 6 {
		return "****"
	}
	return phone[:4] + strings.Repeat("*", len(phone)-7) + phone[len(phone)-3:]
}

func verifyPassword(encoded, password string) bool {
	if strings.HasPrefix(encoded, "$2a$") ||
		strings.HasPrefix(encoded, "$2b$") ||
		strings.HasPrefix(encoded, "$2y$") {
		return bcrypt.CompareHashAndPassword(
			[]byte(encoded),
			[]byte(password),
		) == nil
	}

	parts := strings.Split(encoded, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2_sha256" {
		return false
	}

	iterations, err := strconv.Atoi(parts[1])
	if err != nil || iterations < 10000 || iterations > 1000000 {
		return false
	}

	salt := []byte(parts[2])
	expected, err := hex.DecodeString(parts[3])
	if err != nil {
		return false
	}

	actual := pbkdf2.Key(
		[]byte(password),
		salt,
		iterations,
		len(expected),
		sha256.New,
	)

	return subtle.ConstantTimeCompare(actual, expected) == 1
}

func createSession(userID int, role string) (string, error) {
	token := make([]byte, 32)
	if _, err := rand.Read(token); err != nil {
		return "", err
	}

	key := hex.EncodeToString(token)

	mu.Lock()
	sessions[key] = Session{
		UserID: userID,
		Role:   role,
		Expiry: time.Now().Add(8 * time.Hour),
	}
	mu.Unlock()

	return key, nil
}

func getSession(r *http.Request) (Session, bool) {
	header := r.Header.Get("Authorization")
	if !strings.HasPrefix(header, "Bearer ") {
		return Session{}, false
	}

	token := strings.TrimPrefix(header, "Bearer ")

	mu.RLock()
	session, ok := sessions[token]
	mu.RUnlock()

	if !ok || time.Now().After(session.Expiry) {
		mu.Lock()
		delete(sessions, token)
		mu.Unlock()
		return Session{}, false
	}

	return session, true
}

func auth(roles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			session, ok := getSession(r)
			if !ok {
				jsonResponse(w, http.StatusUnauthorized, map[string]string{
					"error": "Silakan login terlebih dahulu",
				})
				return
			}

			if len(roles) > 0 {
				allowed := false
				for _, role := range roles {
					if session.Role == role {
						allowed = true
					}
				}
				if !allowed {
					jsonResponse(w, http.StatusForbidden, map[string]string{
						"error": "Akses ditolak",
					})
					return
				}
			}

			next.ServeHTTP(w, r)
		})
	}
}

func main() {
	_ = godotenv.Load()

	dbUser := getEnv("DB_USER", "root")
	dbPass := os.Getenv("DB_PASS")
	aesKey = os.Getenv("AES_SECRET_KEY")

	if dbPass == "" || aesKey == "" {
		log.Fatal("DB_PASS dan AES_SECRET_KEY wajib diatur di environment variable / file .env")
	}

	dsn := fmt.Sprintf(
		"%s:%s@tcp(%s:%s)/%s?parseTime=true&charset=utf8mb4",
		dbUser,
		dbPass,
		getEnv("DB_HOST", "127.0.0.1"),
		getEnv("DB_PORT", "3306"),
		getEnv("DB_NAME", "toko_fake"),
	)

	var err error
	db, err = sql.Open("mysql", dsn)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	db.SetMaxOpenConns(50)
	db.SetMaxIdleConns(25)
	db.SetConnMaxLifetime(5 * time.Minute)

	if err := db.Ping(); err != nil {
		log.Fatalf("Koneksi MySQL gagal: %v", err)
	}

	log.Println("Terhubung ke database toko_fake")

	mux := http.NewServeMux()

	mux.HandleFunc("POST /api/login", handleLogin)

	mux.Handle("GET /api/users", auth("admin", "operator")(http.HandlerFunc(handleListUsers)))
	mux.Handle("POST /api/users", auth("admin")(http.HandlerFunc(handleCreateUser)))
	mux.Handle("PUT /api/users/{id}", auth("admin")(http.HandlerFunc(handleUpdateUser)))
	mux.Handle("DELETE /api/users/{id}", auth("admin")(http.HandlerFunc(handleDeleteUser)))

	mux.Handle("GET /api/products", auth("admin", "operator", "pelanggan")(http.HandlerFunc(handleListProducts)))
	mux.Handle("POST /api/products", auth("admin", "operator")(http.HandlerFunc(handleCreateProduct)))
	mux.Handle("PUT /api/products/{id}", auth("admin", "operator")(http.HandlerFunc(handleUpdateProduct)))
	mux.Handle("DELETE /api/products/{id}", auth("admin")(http.HandlerFunc(handleDeleteProduct)))

	mux.Handle("GET /api/transactions", auth("admin", "operator")(http.HandlerFunc(handleSearchTransactions)))
	mux.Handle("POST /api/checkout", auth("admin", "pelanggan")(http.HandlerFunc(handleCheckout)))
	mux.Handle("GET /api/reports", auth("admin", "operator")(http.HandlerFunc(handleLaporan)))

	mux.Handle("/", http.FileServer(http.Dir("../frontend")))

	port := getEnv("APP_PORT", "8080")
	log.Printf("Server berjalan di http://localhost:%s", port)
	log.Fatal(http.ListenAndServe(":"+port, mux))
}

func handleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}

	if err := decodeJSON(r, &req); err != nil ||
		req.Email == "" || req.Password == "" {
		jsonResponse(w, http.StatusBadRequest, map[string]string{
			"error": "Email dan password wajib diisi",
		})
		return
	}

	var id int
	var name, role, hash string

	err := db.QueryRow(
		"SELECT user_id, name, role, password_hash FROM users WHERE email = ?",
		req.Email,
	).Scan(&id, &name, &role, &hash)

	if err != nil || !verifyPassword(hash, req.Password) {
		jsonResponse(w, http.StatusUnauthorized, map[string]string{
			"error": "Email atau password salah",
		})
		return
	}

	if !validRole(role) {
		jsonResponse(w, http.StatusForbidden, map[string]string{
			"error": "Role pengguna tidak valid",
		})
		return
	}

	token, err := createSession(id, role)
	if err != nil {
		jsonResponse(w, http.StatusInternalServerError, map[string]string{
			"error": "Gagal membuat sesi",
		})
		return
	}

	jsonResponse(w, http.StatusOK, map[string]any{
		"message": "Login berhasil",
		"token":   token,
		"user": map[string]any{
			"user_id": id,
			"name":    name,
			"email":   req.Email,
			"role":    role,
		},
	})
}

func handleListUsers(w http.ResponseWriter, r *http.Request) {
	session, _ := getSession(r)

	rows, err := db.Query(`
		SELECT user_id, name, email, role, city,
		       COALESCE(CAST(AES_DECRYPT(phone, ?) AS CHAR), '') AS phone_plain
		FROM users ORDER BY user_id DESC LIMIT 15`, aesKey)
	if err != nil {
		jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": "Gagal mengambil data"})
		return
	}
	defer rows.Close()

	list := []map[string]any{}
	for rows.Next() {
		var id int
		var name, email, role string
		var city, phone sql.NullString

		if err := rows.Scan(&id, &name, &email, &role, &city, &phone); err != nil {
			jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": "Gagal membaca data"})
			return
		}

		displayPhone := phone.String
		if session.Role != "admin" {
			displayPhone = maskPhone(displayPhone)
		}

		list = append(list, map[string]any{
			"user_id": id, "name": name, "email": email,
			"role": role, "city": city.String, "phone": displayPhone,
		})
	}

	jsonResponse(w, http.StatusOK, list)
}

func handleCreateUser(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Password string `json:"password"`
		Role     string `json:"role"`
		City     string `json:"city"`
		Phone    string `json:"phone"`
	}

	if err := decodeJSON(r, &req); err != nil ||
		req.Name == "" || req.Email == "" || req.Password == "" {
		jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "Data user tidak lengkap"})
		return
	}

	if req.Role == "" {
		req.Role = "pelanggan"
	}
	if !validRole(req.Role) {
		jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "Role tidak valid"})
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": "Gagal membuat password"})
		return
	}

	res, err := db.Exec(`
		INSERT INTO users (name, email, password_hash, role, city, phone)
		VALUES (?, ?, ?, ?, ?, AES_ENCRYPT(?, ?))`,
		req.Name, req.Email, string(hash), req.Role, req.City, req.Phone, aesKey)
	if err != nil {
		jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "Gagal menambahkan user"})
		return
	}

	id, _ := res.LastInsertId()
	jsonResponse(w, http.StatusCreated, map[string]any{"user_id": id, "message": "User berhasil dibuat"})
}

func parseID(r *http.Request) (int, error) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("ID tidak valid")
	}
	return id, nil
}

func handleUpdateUser(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		jsonResponse(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	var req struct {
		City string `json:"city"`
		Role string `json:"role"`
	}

	if decodeJSON(r, &req) != nil || !validRole(req.Role) {
		jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "Data tidak valid"})
		return
	}

	res, err := db.Exec("UPDATE users SET city = ?, role = ? WHERE user_id = ?", req.City, req.Role, id)
	if err != nil {
		jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "Gagal memperbarui user"})
		return
	}

	n, _ := res.RowsAffected()
	if n == 0 {
		jsonResponse(w, http.StatusNotFound, map[string]string{"error": "User tidak ditemukan"})
		return
	}
	jsonResponse(w, http.StatusOK, map[string]string{"message": "User diperbarui"})
}

func handleDeleteUser(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		jsonResponse(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	res, err := db.Exec("DELETE FROM users WHERE user_id = ?", id)
	if err != nil {
		jsonResponse(w, http.StatusConflict, map[string]string{"error": "User tidak dapat dihapus karena memiliki transaksi"})
		return
	}

	n, _ := res.RowsAffected()
	if n == 0 {
		jsonResponse(w, http.StatusNotFound, map[string]string{"error": "User tidak ditemukan"})
		return
	}
	jsonResponse(w, http.StatusOK, map[string]string{"message": "User dihapus"})
}

func handleListProducts(w http.ResponseWriter, r *http.Request) {
	q := "%" + r.URL.Query().Get("q") + "%"
	rows, err := db.Query(`
		SELECT product_id, product_name, category, brand, price, stock, rating
		FROM products WHERE product_name LIKE ?
		ORDER BY product_id DESC LIMIT 15`, q)
	if err != nil {
		jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": "Gagal mengambil produk"})
		return
	}
	defer rows.Close()

	list := []map[string]any{}
	for rows.Next() {
		var id, price, stock int
		var name string
		var cat, brand sql.NullString
		var rating sql.NullFloat64

		if err := rows.Scan(&id, &name, &cat, &brand, &price, &stock, &rating); err != nil {
			jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": "Gagal membaca produk"})
			return
		}

		list = append(list, map[string]any{
			"product_id": id, "product_name": name,
			"category": cat.String, "brand": brand.String,
			"price": price, "stock": stock, "rating": rating.Float64,
		})
	}
	jsonResponse(w, http.StatusOK, list)
}

func handleCreateProduct(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name     string  `json:"product_name"`
		Category string  `json:"category"`
		Brand    string  `json:"brand"`
		Price    int     `json:"price"`
		Stock    int     `json:"stock"`
		Rating   float64 `json:"rating"`
	}

	if decodeJSON(r, &req) != nil || req.Name == "" ||
		req.Price < 0 || req.Stock < 0 || req.Rating < 0 || req.Rating > 5 {
		jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "Data produk tidak valid"})
		return
	}

	res, err := db.Exec(`
		INSERT INTO products (product_name, category, brand, price, stock, rating)
		VALUES (?, ?, ?, ?, ?, ?)`,
		req.Name, req.Category, req.Brand, req.Price, req.Stock, req.Rating)
	if err != nil {
		jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "Gagal menambahkan produk"})
		return
	}

	id, _ := res.LastInsertId()
	jsonResponse(w, http.StatusCreated, map[string]any{"product_id": id, "message": "Produk ditambahkan"})
}

func handleUpdateProduct(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		jsonResponse(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	var req struct {
		Price int `json:"price"`
		Stock int `json:"stock"`
	}

	if decodeJSON(r, &req) != nil || req.Price < 0 || req.Stock < 0 {
		jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "Data produk tidak valid"})
		return
	}

	res, err := db.Exec("UPDATE products SET price = ?, stock = ? WHERE product_id = ?", req.Price, req.Stock, id)
	if err != nil {
		jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "Gagal memperbarui produk"})
		return
	}

	n, _ := res.RowsAffected()
	if n == 0 {
		jsonResponse(w, http.StatusNotFound, map[string]string{"error": "Produk tidak ditemukan"})
		return
	}
	jsonResponse(w, http.StatusOK, map[string]string{"message": "Produk diperbarui"})
}

func handleDeleteProduct(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		jsonResponse(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	res, err := db.Exec("DELETE FROM products WHERE product_id = ?", id)
	if err != nil {
		jsonResponse(w, http.StatusConflict, map[string]string{"error": "Produk tidak dapat dihapus karena memiliki transaksi"})
		return
	}

	n, _ := res.RowsAffected()
	if n == 0 {
		jsonResponse(w, http.StatusNotFound, map[string]string{"error": "Produk tidak ditemukan"})
		return
	}
	jsonResponse(w, http.StatusOK, map[string]string{"message": "Produk dihapus"})
}

func handleSearchTransactions(w http.ResponseWriter, r *http.Request) {
	page, err := strconv.Atoi(r.URL.Query().Get("page"))
	if err != nil || page < 1 {
		page = 1
	}
	if page > 1000000 {
		jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "Halaman terlalu besar"})
		return
	}

	limit := 20
	offset := (page - 1) * limit

	where := []string{"1=1"}
	args := []any{}

	if status := r.URL.Query().Get("status"); status != "" {
		if status != "pending" && status != "paid" &&
			status != "shipped" && status != "cancelled" {
			jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "Status tidak valid"})
			return
		}
		where = append(where, "t.status = ?")
		args = append(args, status)
	}

	if userID := r.URL.Query().Get("user_id"); userID != "" {
		id, err := strconv.Atoi(userID)
		if err != nil || id <= 0 {
			jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "User ID tidak valid"})
			return
		}
		where = append(where, "t.user_id = ?")
		args = append(args, id)
	}

	query := fmt.Sprintf(`
		SELECT t.transaction_id, t.user_id, u.name,
		       t.product_id, p.product_name, t.quantity,
		       t.total_price, t.status, t.transaction_date
		FROM transactions t
		JOIN users u ON t.user_id = u.user_id
		JOIN products p ON t.product_id = p.product_id
		WHERE %s
		ORDER BY t.transaction_id DESC
		LIMIT ? OFFSET ?`, strings.Join(where, " AND "))

	args = append(args, limit, offset)
	rows, err := db.Query(query, args...)
	if err != nil {
		jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": "Gagal mencari transaksi"})
		return
	}
	defer rows.Close()

	results := []map[string]any{}
	for rows.Next() {
		var trxID, userID, productID, qty int
		var total uint64
		var userName, productName, status string
		var trxDate time.Time

		if err := rows.Scan(&trxID, &userID, &userName, &productID,
			&productName, &qty, &total, &status, &trxDate); err != nil {
			jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": "Gagal membaca transaksi"})
			return
		}

		results = append(results, map[string]any{
			"transaction_id": trxID, "user_id": userID,
			"user_name": userName, "product_id": productID,
			"product_name": productName, "quantity": qty,
			"total_price": total, "status": status,
			"transaction_date": trxDate,
		})
	}

	jsonResponse(w, http.StatusOK, map[string]any{
		"page": page, "limit": limit, "data": results,
	})
}

func handleCheckout(w http.ResponseWriter, r *http.Request) {
	var req struct {
		UserID        int    `json:"user_id"`
		ProductID     int    `json:"product_id"`
		Quantity      int    `json:"quantity"`
		PaymentMethod string `json:"payment_method"`
	}

	if decodeJSON(r, &req) != nil || req.UserID <= 0 ||
		req.ProductID <= 0 || req.Quantity <= 0 || req.Quantity > 100 {
		jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "Input checkout tidak valid"})
		return
	}

	session, _ := getSession(r)
	if session.Role == "pelanggan" && session.UserID != req.UserID {
		jsonResponse(w, http.StatusForbidden, map[string]string{"error": "Tidak boleh menggunakan akun pengguna lain"})
		return
	}

	if req.PaymentMethod == "" {
		req.PaymentMethod = "qris"
	}

	switch req.PaymentMethod {
	case "transfer_bank", "e_wallet", "virtual_account", "kartu_kredit", "qris":
	default:
		jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "Metode pembayaran tidak valid"})
		return
	}

	tx, err := db.Begin()
	if err != nil {
		jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": "Gagal memulai transaksi"})
		return
	}
	defer tx.Rollback()

	var unitPrice, stock int
	err = tx.QueryRow(
		"SELECT price, stock FROM products WHERE product_id = ? FOR UPDATE",
		req.ProductID,
	).Scan(&unitPrice, &stock)

	if err != nil {
		jsonResponse(w, http.StatusNotFound, map[string]string{"error": "Produk tidak ditemukan"})
		return
	}

	if stock < req.Quantity {
		jsonResponse(w, http.StatusConflict, map[string]string{"error": "Stok tidak mencukupi"})
		return
	}

	if _, err := tx.Exec(
		"UPDATE products SET stock = stock - ? WHERE product_id = ?",
		req.Quantity, req.ProductID,
	); err != nil {
		jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": "Gagal memperbarui stok"})
		return
	}

	total := uint64(unitPrice) * uint64(req.Quantity)

	res, err := tx.Exec(`
		INSERT INTO transactions
		(user_id, product_id, quantity, unit_price, total_price, status)
		VALUES (?, ?, ?, ?, ?, 'paid')`,
		req.UserID, req.ProductID, req.Quantity, unitPrice, total)
	if err != nil {
		jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": "Gagal membuat transaksi"})
		return
	}

	trxID, err := res.LastInsertId()
	if err != nil {
		jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": "Gagal membaca ID transaksi"})
		return
	}

	_, err = tx.Exec(`
		INSERT INTO payments (transaction_id, payment_method, amount)
		VALUES (?, ?, ?)`, trxID, req.PaymentMethod, total)
	if err != nil {
		jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": "Gagal membuat pembayaran"})
		return
	}

	if err := tx.Commit(); err != nil {
		jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": "Gagal menyimpan checkout"})
		return
	}

	jsonResponse(w, http.StatusCreated, map[string]any{
		"message":        "Checkout berhasil",
		"transaction_id": trxID,
		"total_price":    total,
	})
}

func handleReports(w http.ResponseWriter, r *http.Request) {
	rows, err := db.Query(`
		SELECT p.product_id, p.product_name,
		       SUM(t.quantity), SUM(t.total_price)
		FROM transactions t
		JOIN products p ON t.product_id = p.product_id
		WHERE t.status IN ('paid', 'shipped')
		GROUP BY p.product_id, p.product_name
		ORDER BY SUM(t.quantity) DESC
		LIMIT 10`)
	if err != nil {
		jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": "Gagal membuat laporan"})
		return
	}
	defer rows.Close()

	top := []map[string]any{}
	for rows.Next() {
		var id int
		var name string
		var qty, omzet uint64

		if err := rows.Scan(&id, &name, &qty, &omzet); err != nil {
			jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": "Gagal membaca laporan"})
			return
		}

		top = append(top, map[string]any{
			"product_id": id, "product_name": name,
			"total_terjual": qty, "omzet": omzet,
		})
	}

	jsonResponse(w, http.StatusOK, map[string]any{
		"top_10_products": top,
	})
}