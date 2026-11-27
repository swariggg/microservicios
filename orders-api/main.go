package main

import (
	"cmp"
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

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, msg string) {
	reply(w, status, map[string]string{"error": msg})
}

func sendOrder(w http.ResponseWriter, status int, id any) {
	var o Order
	if db.QueryRow("SELECT * FROM orders WHERE id = ?", id).Scan(&o.ID, &o.Product, &o.Quantity, &o.Total, &o.Status, &o.Date) != nil {
		fail(w, 404, "Pedido no encontrado")
		return
	}
	reply(w, status, o)
}

func main() {
	db, _ = sql.Open("sqlite", cmp.Or(os.Getenv("DB_PATH"), "orders.db"))
	db.SetMaxOpenConns(1) // SQLite solo admite un escritor a la vez
	db.Exec("CREATE TABLE IF NOT EXISTS orders (id INTEGER PRIMARY KEY AUTOINCREMENT, product TEXT, quantity INTEGER, total REAL, status TEXT, date TEXT)")

	http.HandleFunc("POST /orders", func(w http.ResponseWriter, r *http.Request) {
		var o Order
		if json.NewDecoder(r.Body).Decode(&o) != nil {
			fail(w, 400, "JSON invalido")
			return
		}
		res, err := db.Exec("INSERT INTO orders (product, quantity, total, status, date) VALUES (?, ?, ?, 'pendiente', ?)",
			o.Product, o.Quantity, o.Total, time.Now().Format(time.RFC3339))
		if err != nil {
			fail(w, 500, err.Error())
			return
		}
		id, _ := res.LastInsertId()
		sendOrder(w, 201, id)
	})

	http.HandleFunc("GET /orders", func(w http.ResponseWriter, r *http.Request) {
		list := []Order{}
		rows, _ := db.Query("SELECT * FROM orders")
		for rows.Next() {
			var o Order
			rows.Scan(&o.ID, &o.Product, &o.Quantity, &o.Total, &o.Status, &o.Date)
			list = append(list, o)
		}
		rows.Close()
		reply(w, 200, list)
	})

	http.HandleFunc("GET /orders/{id}", func(w http.ResponseWriter, r *http.Request) {
		sendOrder(w, 200, r.PathValue("id"))
	})

	// Solo actualiza el estado, como pide la actividad
	http.HandleFunc("PUT /orders/{id}", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Status string }
		if json.NewDecoder(r.Body).Decode(&body) != nil || body.Status == "" {
			fail(w, 400, "Falta status")
			return
		}
		if _, err := db.Exec("UPDATE orders SET status = ? WHERE id = ?", body.Status, r.PathValue("id")); err != nil {
			fail(w, 500, err.Error())
			return
		}
		sendOrder(w, 200, r.PathValue("id"))
	})

	http.HandleFunc("DELETE /orders/{id}", func(w http.ResponseWriter, r *http.Request) {
		res, err := db.Exec("DELETE FROM orders WHERE id = ?", r.PathValue("id"))
		if err != nil {
			fail(w, 500, err.Error())
		} else if n, _ := res.RowsAffected(); n == 0 {
			fail(w, 404, "Pedido no encontrado")
		} else {
			reply(w, 200, map[string]string{"message": "Pedido eliminado"})
		}
	})

	http.ListenAndServe(":8002", nil)
}
