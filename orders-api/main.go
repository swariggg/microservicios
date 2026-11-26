package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"os"
	"time"

	_ "modernc.org/sqlite"
)

type Order struct {
	ID       int64   `json:"id"`
	Product  string  `json:"product"`
	Quantity int     `json:"quantity"`
	Total    float64 `json:"total"`
	Status   string  `json:"status"`
	Date     string  `json:"date"`
}

var db *sql.DB

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func getOrder(id any) (o Order, err error) {
	err = db.QueryRow("SELECT * FROM orders WHERE id = ?", id).Scan(&o.ID, &o.Product, &o.Quantity, &o.Total, &o.Status, &o.Date)
	return
}

// Responde 404 si la consulta no afecto ninguna fila
func checkAffected(w http.ResponseWriter, res sql.Result, err error) bool {
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return false
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeJSON(w, 404, map[string]string{"error": "Pedido no encontrado"})
		return false
	}
	return true
}

func main() {
	path := os.Getenv("DB_PATH")
	if path == "" {
		path = "orders.db"
	}
	db, _ = sql.Open("sqlite", path)
	db.SetMaxOpenConns(1) // SQLite solo admite un escritor a la vez
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS orders (id INTEGER PRIMARY KEY AUTOINCREMENT,
		product TEXT, quantity INTEGER, total REAL, status TEXT, date TEXT)`); err != nil {
		panic(err)
	}

	http.HandleFunc("POST /orders", func(w http.ResponseWriter, r *http.Request) {
		var o Order
		if err := json.NewDecoder(r.Body).Decode(&o); err != nil {
			writeJSON(w, 400, map[string]string{"error": "JSON invalido"})
			return
		}
		res, err := db.Exec("INSERT INTO orders (product, quantity, total, status, date) VALUES (?, ?, ?, 'pendiente', ?)",
			o.Product, o.Quantity, o.Total, time.Now().Format(time.RFC3339))
		if !checkAffected(w, res, err) {
			return
		}
		id, _ := res.LastInsertId()
		o, _ = getOrder(id)
		writeJSON(w, 201, o)
	})

	http.HandleFunc("GET /orders", func(w http.ResponseWriter, r *http.Request) {
		rows, err := db.Query("SELECT * FROM orders")
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		defer rows.Close()
		list := []Order{}
		for rows.Next() {
			var o Order
			rows.Scan(&o.ID, &o.Product, &o.Quantity, &o.Total, &o.Status, &o.Date)
			list = append(list, o)
		}
		writeJSON(w, 200, list)
	})

	http.HandleFunc("GET /orders/{id}", func(w http.ResponseWriter, r *http.Request) {
		if o, err := getOrder(r.PathValue("id")); err == nil {
			writeJSON(w, 200, o)
		} else {
			writeJSON(w, 404, map[string]string{"error": "Pedido no encontrado"})
		}
	})

	// Solo actualiza el estado, como pide la actividad
	http.HandleFunc("PUT /orders/{id}", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Status string `json:"status"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Status == "" {
			writeJSON(w, 400, map[string]string{"error": "Falta status"})
			return
		}
		res, err := db.Exec("UPDATE orders SET status = ? WHERE id = ?", body.Status, r.PathValue("id"))
		if checkAffected(w, res, err) {
			o, _ := getOrder(r.PathValue("id"))
			writeJSON(w, 200, o)
		}
	})

	http.HandleFunc("DELETE /orders/{id}", func(w http.ResponseWriter, r *http.Request) {
		res, err := db.Exec("DELETE FROM orders WHERE id = ?", r.PathValue("id"))
		if checkAffected(w, res, err) {
			writeJSON(w, 200, map[string]string{"message": "Pedido eliminado"})
		}
	})

	println("Orders API en http://localhost:8002")
	http.ListenAndServe(":8002", nil)
}
