package main

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"crypto/rand"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	_ "modernc.org/sqlite"
)

// ID es int en SQLite y string (UUID) en DynamoDB
type Order struct {
	ID       any     `json:"id" dynamodbav:"id"`
	Product  string  `json:"product" dynamodbav:"product"`
	Quantity int     `json:"quantity" dynamodbav:"quantity"`
	Total    float64 `json:"total" dynamodbav:"total"`
	Status   string  `json:"status" dynamodbav:"status"`
	Date     string  `json:"date" dynamodbav:"date"`
}

type store interface {
	create(o Order) (string, error)
	list() ([]Order, error)
	get(id string) (*Order, error) // nil si no existe
	setStatus(id, status string) error
	delete(id string) (bool, error)
}

// ---------- SQLite ----------

type sqliteStore struct{ db *sql.DB }

func newSqlite() *sqliteStore {
	db, err := sql.Open("sqlite", cmp.Or(os.Getenv("DB_PATH"), "orders.db"))
	if err != nil {
		log.Fatal(err)
	}
	db.SetMaxOpenConns(1) // SQLite solo admite un escritor a la vez
	db.Exec("CREATE TABLE IF NOT EXISTS orders (id INTEGER PRIMARY KEY AUTOINCREMENT, product TEXT, quantity INTEGER, total REAL, status TEXT, date TEXT)")
	return &sqliteStore{db}
}

func (s *sqliteStore) create(o Order) (string, error) {
	res, err := s.db.Exec("INSERT INTO orders (product, quantity, total, status, date) VALUES (?, ?, ?, ?, ?)",
		o.Product, o.Quantity, o.Total, o.Status, o.Date)
	if err != nil {
		return "", err
	}
	id, _ := res.LastInsertId()
	return strconv.FormatInt(id, 10), nil
}

func (s *sqliteStore) list() ([]Order, error) {
	list := []Order{}
	rows, err := s.db.Query("SELECT * FROM orders")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var o Order
		rows.Scan(&o.ID, &o.Product, &o.Quantity, &o.Total, &o.Status, &o.Date)
		list = append(list, o)
	}
	return list, nil
}

func (s *sqliteStore) get(id string) (*Order, error) {
	var o Order
	err := s.db.QueryRow("SELECT * FROM orders WHERE id = ?", id).Scan(&o.ID, &o.Product, &o.Quantity, &o.Total, &o.Status, &o.Date)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &o, err
}

func (s *sqliteStore) setStatus(id, status string) error {
	_, err := s.db.Exec("UPDATE orders SET status = ? WHERE id = ?", status, id)
	return err
}

func (s *sqliteStore) delete(id string) (bool, error) {
	res, err := s.db.Exec("DELETE FROM orders WHERE id = ?", id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// ---------- DynamoDB ----------

type dynamoStore struct {
	c     *dynamodb.Client
	table *string
}

func newDynamo() *dynamoStore {
	cfg, err := config.LoadDefaultConfig(context.Background())
	if err != nil {
		log.Fatal(err)
	}
	c := dynamodb.NewFromConfig(cfg, func(o *dynamodb.Options) {
		// DYNAMODB_ENDPOINT solo se usa para probar con DynamoDB Local; en AWS queda vacio
		if e := os.Getenv("DYNAMODB_ENDPOINT"); e != "" {
			o.BaseEndpoint = aws.String(e)
		}
	})
	return &dynamoStore{c, aws.String(os.Getenv("DYNAMODB_TABLE"))}
}

func key(id string) map[string]types.AttributeValue {
	return map[string]types.AttributeValue{"id": &types.AttributeValueMemberS{Value: id}}
}

func (s *dynamoStore) create(o Order) (string, error) {
	id := rand.Text()
	o.ID = id
	item, err := attributevalue.MarshalMap(o)
	if err != nil {
		return "", err
	}
	_, err = s.c.PutItem(context.Background(), &dynamodb.PutItemInput{TableName: s.table, Item: item})
	return id, err
}

func (s *dynamoStore) list() ([]Order, error) {
	list := []Order{}
	p := dynamodb.NewScanPaginator(s.c, &dynamodb.ScanInput{TableName: s.table})
	for p.HasMorePages() {
		page, err := p.NextPage(context.Background())
		if err != nil {
			return nil, err
		}
		var orders []Order
		if err := attributevalue.UnmarshalListOfMaps(page.Items, &orders); err != nil {
			return nil, err
		}
		list = append(list, orders...)
	}
	return list, nil
}

func (s *dynamoStore) get(id string) (*Order, error) {
	res, err := s.c.GetItem(context.Background(), &dynamodb.GetItemInput{TableName: s.table, Key: key(id)})
	if err != nil || res.Item == nil {
		return nil, err
	}
	var o Order
	return &o, attributevalue.UnmarshalMap(res.Item, &o)
}

func (s *dynamoStore) setStatus(id, status string) error {
	_, err := s.c.UpdateItem(context.Background(), &dynamodb.UpdateItemInput{
		TableName:                 s.table,
		Key:                       key(id),
		UpdateExpression:          aws.String("SET #s = :s"),
		ConditionExpression:       aws.String("attribute_exists(id)"), // sin esto UpdateItem crearia el pedido
		ExpressionAttributeNames:  map[string]string{"#s": "status"},
		ExpressionAttributeValues: map[string]types.AttributeValue{":s": &types.AttributeValueMemberS{Value: status}},
	})
	var missing *types.ConditionalCheckFailedException
	if errors.As(err, &missing) {
		return nil // el GET posterior responde 404
	}
	return err
}

func (s *dynamoStore) delete(id string) (bool, error) {
	res, err := s.c.DeleteItem(context.Background(), &dynamodb.DeleteItemInput{
		TableName: s.table, Key: key(id), ReturnValues: types.ReturnValueAllOld,
	})
	if err != nil {
		return false, err
	}
	return len(res.Attributes) > 0, nil
}

// ---------- HTTP ----------

var db store

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, msg string) {
	reply(w, status, map[string]string{"error": msg})
}

func sendOrder(w http.ResponseWriter, status int, id string) {
	o, err := db.get(id)
	if err != nil {
		fail(w, 500, err.Error())
	} else if o == nil {
		fail(w, 404, "Pedido no encontrado")
	} else {
		reply(w, status, o)
	}
}

func main() {
	if os.Getenv("DB_TYPE") == "dynamodb" {
		db = newDynamo()
	} else {
		db = newSqlite()
	}

	http.HandleFunc("POST /orders", func(w http.ResponseWriter, r *http.Request) {
		var o Order
		if json.NewDecoder(r.Body).Decode(&o) != nil {
			fail(w, 400, "JSON invalido")
			return
		}
		o.Status = "pendiente"
		o.Date = time.Now().Format(time.RFC3339)
		id, err := db.create(o)
		if err != nil {
			fail(w, 500, err.Error())
			return
		}
		sendOrder(w, 201, id)
	})

	http.HandleFunc("GET /orders", func(w http.ResponseWriter, r *http.Request) {
		list, err := db.list()
		if err != nil {
			fail(w, 500, err.Error())
			return
		}
		reply(w, 200, list)
	})

	http.HandleFunc("GET /orders/{id}", func(w http.ResponseWriter, r *http.Request) {
		sendOrder(w, 200, r.PathValue("id"))
	})

	http.HandleFunc("PUT /orders/{id}", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Status string }
		if json.NewDecoder(r.Body).Decode(&body) != nil || body.Status == "" {
			fail(w, 400, "Falta status")
			return
		}
		if err := db.setStatus(r.PathValue("id"), body.Status); err != nil {
			fail(w, 500, err.Error())
			return
		}
		sendOrder(w, 200, r.PathValue("id"))
	})

	http.HandleFunc("DELETE /orders/{id}", func(w http.ResponseWriter, r *http.Request) {
		found, err := db.delete(r.PathValue("id"))
		if err != nil {
			fail(w, 500, err.Error())
		} else if !found {
			fail(w, 404, "Pedido no encontrado")
		} else {
			reply(w, 200, map[string]string{"message": "Pedido eliminado"})
		}
	})

	http.ListenAndServe(":8002", nil)
}
