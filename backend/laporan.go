package main

import (
	"net/http"
	"sync"
	"time"
)


var (
	laporanMu     sync.Mutex
	laporanData   []map[string]any
	laporanSampai time.Time
)


const laporanSQL = `
	SELECT p.product_id, p.product_name, x.total_terjual, x.omzet
	FROM (
		SELECT product_id, SUM(quantity) AS total_terjual, SUM(total_price) AS omzet
		FROM transactions
		WHERE status IN ('paid', 'shipped')
		GROUP BY product_id
		ORDER BY total_terjual DESC
		LIMIT 10
	) x
	JOIN products p ON p.product_id = x.product_id
	ORDER BY x.total_terjual DESC`

func ambilLaporan() ([]map[string]any, error) {
	
	laporanMu.Lock()
	defer laporanMu.Unlock()

	if time.Now().Before(laporanSampai) {
		return laporanData, nil
	}

	rows, err := db.Query(laporanSQL)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	top := []map[string]any{}
	for rows.Next() {
		var id int
		var name string
		var qty, omzet uint64
		if err := rows.Scan(&id, &name, &qty, &omzet); err != nil {
			return nil, err
		}
		top = append(top, map[string]any{
			"product_id": id, "product_name": name,
			"total_terjual": qty, "omzet": omzet,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	laporanData = top
	laporanSampai = time.Now().Add(60 * time.Second)
	return top, nil
}

func handleLaporan(w http.ResponseWriter, r *http.Request) {
	top, err := ambilLaporan()
	if err != nil {
		jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": "Gagal membuat laporan"})
		return
	}
	jsonResponse(w, http.StatusOK, map[string]any{"top_10_products": top})
}