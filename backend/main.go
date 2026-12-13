package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/joho/godotenv"
	"golang.org/x/crypto/bcrypt"
)

var db *sql.DB

func main() {
	_ = godotenv.Load()

	dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?parseTime=true",
		os.Getenv("DB_USER"),
		os.Getenv("DB_PASS"),
		os.Getenv("DB_HOST"),
		os.Getenv("DB_PORT"),
		os.Getenv("DB_NAME"),
	)

	var err error
	db, err = sql.Open("mysql", dsn)
	if err != nil {
		log.Fatal("Gagal inisialisasi DB:", err)
	}
	defer db.Close()

	// Konfigurasi Connection Pool (dicatat saat Stress Test JMeter Tahap 4)
	db.SetMaxOpenConns(50)
	db.SetMaxIdleConns(25)
	db.SetConnMaxLifetime(5 * time.Minute)

	if err := db.Ping(); err != nil {
		log.Fatal("Gagal terhubung ke MySQL:", err)
	}
	log.Println("Berhasil terhubung ke database toko_fake!")

	mux := http.NewServeMux()

	// Login Multi-Role (pakai email)
	mux.HandleFunc("POST /api/login", handleLogin)

	// CRUD Tabel Master 1: products
	mux.HandleFunc("GET /api/products", handleGetProducts)
	mux.HandleFunc("POST /api/products", handleCreateProduct)
	mux.HandleFunc("PUT /api/products/{id}", handleUpdateProduct)
	mux.HandleFunc("DELETE /api/products/{id}", handleDeleteProduct)

	// CRUD Tabel Master 2: users
	mux.HandleFunc("GET /api/users", handleGetUsers)
	mux.HandleFunc("POST /api/users", handleCreateUser)
	mux.HandleFunc("PUT /api/users/{id}", handleUpdateUser)
	mux.HandleFunc("DELETE /api/users/{id}", handleDeleteUser)

	// Pencarian & Filter Tabel Besar (transactions >= 1 Juta Baris) + Paginasi
	mux.HandleFunc("GET /api/transactions", handleSearchTransactions)

	// Transaksi Multi-Tabel (transactions + payments + update stock products)
	mux.HandleFunc("POST /api/checkout", handleCheckout)

	// Laporan 
	mux.HandleFunc("GET /api/laporan", handleLaporan)

	port := os.Getenv("APP_PORT")
	if port == "" {
		port = "8080"
	}

	log.Println("Server berjalan di http://localhost:" + port)
	log.Fatal(http.ListenAndServe(":"+port, withCORS(mux)))
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusOK)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

// LOGIN MULTI-ROLE
func handleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Format JSON tidak valid"})
		return
	}

	var userID int
	var name, passwordHash, role string
	err := db.QueryRow(
		"SELECT user_id, name, password_hash, role FROM users WHERE email = ?",
		req.Email,
	).Scan(&userID, &name, &passwordHash, &role)

	if err == sql.ErrNoRows || bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(req.Password)) != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Email atau password salah"})
		return
	} else if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     "session_role",
		Value:    fmt.Sprintf("%d:%s", userID, role),
		Path:     "/",
		HttpOnly: true,
	})

	writeJSON(w, http.StatusOK, map[string]any{
		"message": "Login berhasil",
		"user_id": userID,
		"name":    name,
		"role":    role,
	})
}
// CRUD MASTER 1: PRODUCTS
func handleGetProducts(w http.ResponseWriter, r *http.Request) {
	rows, err := db.Query("SELECT product_id, product_name, category, brand, price, stock, rating FROM products ORDER BY product_id DESC LIMIT 100")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	defer rows.Close()

	var list []map[string]any
	for rows.Next() {
		var id, price, stock int
		var name string
		var category, brand sql.NullString
		var rating sql.NullFloat64
		if err := rows.Scan(&id, &name, &category, &brand, &price, &stock, &rating); err != nil {
			continue
		}
		list = append(list, map[string]any{
			"product_id":   id,
			"product_name": name,
			"category":     category.String,
			"brand":        brand.String,
			"price":        price,
			"stock":        stock,
			"rating":       rating.Float64,
		})
	}
	writeJSON(w, http.StatusOK, list)
}

func handleCreateProduct(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ProductName string  `json:"product_name"`
		Category    string  `json:"category"`
		Brand       string  `json:"brand"`
		Price       int     `json:"price"`
		Stock       int     `json:"stock"`
		Rating      float64 `json:"rating"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Input tidak valid"})
		return
	}

	res, err := db.Exec(
		"INSERT INTO products (product_name, category, brand, price, stock, rating) VALUES (?, ?, ?, ?, ?, ?)",
		req.ProductName, req.Category, req.Brand, req.Price, req.Stock, req.Rating,
	)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	lastID, _ := res.LastInsertId()
	writeJSON(w, http.StatusCreated, map[string]any{"message": "Produk ditambahkan", "product_id": lastID})
}

func handleUpdateProduct(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		ProductName string  `json:"product_name"`
		Category    string  `json:"category"`
		Brand       string  `json:"brand"`
		Price       int     `json:"price"`
		Stock       int     `json:"stock"`
		Rating      float64 `json:"rating"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Input tidak valid"})
		return
	}

	_, err := db.Exec(
		"UPDATE products SET product_name = ?, category = ?, brand = ?, price = ?, stock = ?, rating = ? WHERE product_id = ?",
		req.ProductName, req.Category, req.Brand, req.Price, req.Stock, req.Rating, id,
	)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "Produk diperbarui"})
}

func handleDeleteProduct(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	_, err := db.Exec("DELETE FROM products WHERE product_id = ?", id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "Produk dihapus"})
}

// CRUD MASTER 2: USERS
func handleGetUsers(w http.ResponseWriter, r *http.Request) {
	rows, err := db.Query("SELECT user_id, name, email, role, city FROM users ORDER BY user_id DESC LIMIT 100")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	defer rows.Close()

	var list []map[string]any
	for rows.Next() {
		var id int
		var name, email, role string
		var city sql.NullString
		if err := rows.Scan(&id, &name, &email, &role, &city); err != nil {
			continue
		}
		list = append(list, map[string]any{
			"user_id": id,
			"name":    name,
			"email":   email,
			"role":    role,
			"city":    city.String,
		})
	}
	writeJSON(w, http.StatusOK, list)
}

func handleCreateUser(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Password string `json:"password"`
		Role     string `json:"role"`
		City     string `json:"city"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Input tidak valid"})
		return
	}
	if req.Role == "" {
		req.Role = "pelanggan"
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Gagal enkripsi password"})
		return
	}

	res, err := db.Exec(
		"INSERT INTO users (name, email, password_hash, role, city) VALUES (?, ?, ?, ?, ?)",
		req.Name, req.Email, string(hash), req.Role, req.City,
	)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	lastID, _ := res.LastInsertId()
	writeJSON(w, http.StatusCreated, map[string]any{"message": "User ditambahkan", "user_id": lastID})
}

func handleUpdateUser(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Name string `json:"name"`
		Role string `json:"role"`
		City string `json:"city"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Input tidak valid"})
		return
	}

	_, err := db.Exec("UPDATE users SET name = ?, role = ?, city = ? WHERE user_id = ?", req.Name, req.Role, req.City, id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "User diperbarui"})
}

func handleDeleteUser(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	_, err := db.Exec("DELETE FROM users WHERE user_id = ?", id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "User dihapus"})
}

// PENCARIAN & FILTER TABEL BESAR (TRANSACTIONS >= 1 JUTA BARIS)
func handleSearchTransactions(w http.ResponseWriter, r *http.Request) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit < 1 || limit > 100 {
		limit = 20 
	}
	offset := (page - 1) * limit

	status := r.URL.Query().Get("status")
	userID := r.URL.Query().Get("user_id")
	productID := r.URL.Query().Get("product_id")

	query := "SELECT transaction_id, user_id, product_id, quantity, unit_price, total_price, status, transaction_date FROM transactions WHERE 1=1"
	var args []any

	if status != "" {
		query += " AND status = ?"
		args = append(args, status)
	}
	if userID != "" {
		query += " AND user_id = ?"
		args = append(args, userID)
	}
	if productID != "" {
		query += " AND product_id = ?"
		args = append(args, productID)
	}

	query += " ORDER BY transaction_id DESC LIMIT ? OFFSET ?"
	args = append(args, limit, offset)

	rows, err := db.Query(query, args...)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	defer rows.Close()

	var results []map[string]any
	for rows.Next() {
		var trxID, uID, pID, qty, unitPrice int
		var totalPrice uint64
		var st string
		var trxDate time.Time
		if err := rows.Scan(&trxID, &uID, &pID, &qty, &unitPrice, &totalPrice, &st, &trxDate); err != nil {
			continue
		}
		results = append(results, map[string]any{
			"transaction_id":   trxID,
			"user_id":          uID,
			"product_id":       pID,
			"quantity":         qty,
			"unit_price":       unitPrice,
			"total_price":      totalPrice,
			"status":           st,
			"transaction_date": trxDate.Format("2006-01-02 15:04:05"),
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"page":  page,
		"limit": limit,
		"data":  results,
	})
}


func handleCheckout(w http.ResponseWriter, r *http.Request) {
	var req struct {
		UserID        int    `json:"user_id"`
		ProductID     int    `json:"product_id"`
		Quantity      int    `json:"quantity"`
		PaymentMethod string `json:"payment_method"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Quantity <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Data checkout tidak valid"})
		return
	}
	if req.PaymentMethod == "" {
		req.PaymentMethod = "transfer_bank"
	}

	tx, err := db.Begin()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	defer tx.Rollback()

	
	var unitPrice, stock int
	err = tx.QueryRow("SELECT price, stock FROM products WHERE product_id = ? FOR UPDATE", req.ProductID).Scan(&unitPrice, &stock)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Produk tidak ditemukan"})
		return
	}
	if stock < req.Quantity {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Stok produk tidak mencukupi"})
		return
	}

	totalPrice := uint64(unitPrice) * uint64(req.Quantity)

	
	res, err := tx.Exec(
		"INSERT INTO transactions (user_id, product_id, quantity, unit_price, total_price, status) VALUES (?, ?, ?, ?, ?, 'paid')",
		req.UserID, req.ProductID, req.Quantity, unitPrice, totalPrice,
	)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	transactionID, _ := res.LastInsertId()


	_, err = tx.Exec(
		"INSERT INTO payments (transaction_id, payment_method, amount) VALUES (?, ?, ?)",
		transactionID, req.PaymentMethod, totalPrice,
	)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	
	_, err = tx.Exec("UPDATE products SET stock = stock - ? WHERE product_id = ?", req.Quantity, req.ProductID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	if err := tx.Commit(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"message":        "Transaksi & pembayaran berhasil",
		"transaction_id": transactionID,
		"total_price":    totalPrice,
		"status":         "paid",
	})
}


func handleLaporan(w http.ResponseWriter, r *http.Request) {
	rows, err := db.Query(`
		SELECT DATE_FORMAT(transaction_date, '%Y-%m') AS bulan,
		       COUNT(*) AS jumlah_transaksi,
		       COALESCE(SUM(total_price), 0) AS total_pendapatan
		FROM transactions
		GROUP BY bulan
		ORDER BY bulan DESC
		LIMIT 12
	`)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	defer rows.Close()

	var laporan []map[string]any
	for rows.Next() {
		var bulan string
		var jumlah int
		var pendapatan uint64
		if err := rows.Scan(&bulan, &jumlah, &pendapatan); err != nil {
			continue
		}
		laporan = append(laporan, map[string]any{
			"bulan":            bulan,
			"jumlah_transaksi": jumlah,
			"total_pendapatan": pendapatan,
		})
	}
	writeJSON(w, http.StatusOK, laporan)
}