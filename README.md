# Microservicios con Docker Compose

Cuatro APIs independientes, cada una con su propia base SQLite y su propio volumen de Docker.

| API | Lenguaje | Puerto | Base de datos |
|---|---|---|---|
| Users | Python (FastAPI) | 8000 | users.db |
| Auth | Java | 8001 | auth.db |
| Orders | Go | 8002 | orders.db |
| Products | JavaScript (Node) | 8003 | products.db |

## Ejecutar

Solo se necesita Docker.

```bash
docker compose up -d --build   # levantar
docker compose ps              # ver estado
docker compose logs            # ver logs
docker compose down            # detener (los datos se mantienen)
docker compose down -v         # detener y borrar los datos
```

## Endpoints

**Users (8000)**: `POST /users`, `GET /users`, `GET /users/{id}`, `PUT /users/{id}`, `DELETE /users/{id}`. Documentación en http://localhost:8000/docs

**Auth (8001)**: `GET /health`, `POST /login`, `GET /logins` (historial de intentos). Usuarios de prueba: `admin`/`admin123` y `ana`/`ana123`.

**Orders (8002)**: `POST /orders`, `GET /orders`, `GET /orders/{id}`, `PUT /orders/{id}` (cambia el estado), `DELETE /orders/{id}`

**Products (8003)**: `POST /products`, `GET /products`, `GET /products/{id}`, `PUT /products/{id}`, `DELETE /products/{id}`

## Ejemplos

```bash
curl -X POST localhost:8000/users -H "Content-Type: application/json" -d '{"name":"Ana","email":"ana@x.com","password":"123"}'
curl -X POST localhost:8001/login -H "Content-Type: application/json" -d '{"username":"admin","password":"admin123"}'
curl -X POST localhost:8002/orders -H "Content-Type: application/json" -d '{"product":"Mouse","quantity":2,"total":50}'
curl -X PUT localhost:8002/orders/1 -H "Content-Type: application/json" -d '{"status":"enviado"}'
curl -X POST localhost:8003/products -H "Content-Type: application/json" -d '{"name":"Mouse","price":20,"stock":5}'
```

## Persistencia

Cada API guarda su base en `/data` dentro de su contenedor, y ahí se monta su propio volumen (`users-data`, `auth-data`, `orders-data`, `products-data`). Por eso los datos siguen después de `docker compose down` y `up`.

## Capturas

**Contenedores corriendo**

![docker compose](image.png)

**Pruebas de endpoints**

![endpoints](image-1.png)

**Persistencia tras reiniciar**

![docker compose down](image-2.png)
![docker compose up](image-3.png)
