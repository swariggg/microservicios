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

## Base de datos: SQLite en local, DynamoDB en AWS

Es el mismo código en los dos entornos. La base se elige con variables de entorno:

| Variable | Valor | Efecto |
|---|---|---|
| `DB_TYPE` | vacío o `sqlite` (por defecto) | Usa SQLite en `DB_PATH` (`/data/*.db`) |
| `DB_TYPE` | `dynamodb` | Usa la tabla `DYNAMODB_TABLE` |
| `DYNAMODB_TABLE` | `users_table`, `auth_table`, `orders_table`, `products_table` | Tabla propia de cada servicio |
| `DYNAMODB_ENDPOINT` | opcional | Solo para probar con DynamoDB Local; en AWS va vacía |

En AWS no hay claves en el código ni en las variables: cada tarea usa su rol IAM, que solo permite acceder a su propia tabla. Las tablas tienen la clave de partición `id` (String), y los IDs son UUID en vez de enteros. En Auth, una sola tabla guarda las credenciales (`user#<nombre>`) y el historial de logins (`login#<uuid>`).

## Arquitectura en AWS

```
Internet ──► Fargate (ECS, clúster "microservicios")
              ├─ users-api    :8000 ──► users_table    (rol users-task-role)
              ├─ auth-api     :8001 ──► auth_table     (rol auth-task-role)
              ├─ orders-api   :8002 ──► orders_table   (rol orders-task-role)
              └─ products-api :8003 ──► products_table (rol products-task-role)
Imágenes: Amazon ECR (un repositorio por API) · Logs: CloudWatch (/ecs/<api>)
```

Cada API corre como un servicio Fargate independiente, con IP pública y un grupo de seguridad que abre los puertos 8000 a 8003.

## Despliegue en AWS (región us-east-1)

Se hizo desde AWS CloudShell, con el repositorio clonado.

1. **ECR**: `aws ecr create-repository --repository-name <api>`, `docker login` con `aws ecr get-login-password`, y `docker build` + `docker push` de las cuatro imágenes (`users-api`, `auth-api`, `orders-api`, `products-api`).
2. **DynamoDB**: cuatro tablas con clave de partición `id` (String), modo `PAY_PER_REQUEST`.
3. **IAM**: el rol `ecsTaskExecutionRole` (descargar imágenes y escribir logs) y un rol de tarea por API, con permisos `GetItem`, `PutItem`, `UpdateItem`, `DeleteItem` y `Scan` solo sobre su tabla.
4. **CloudWatch**: grupos de logs `/ecs/<api>`.
5. **ECS**: clúster `microservicios`, cuatro definiciones de tarea (Fargate, `awsvpc`) con las variables `DB_TYPE=dynamodb` y `DYNAMODB_TABLE`, y cuatro servicios con IP pública.

Las tareas de Auth usan 1 GB de memoria (Java); las demás, 512 MB.

## Validación

- Los cuatro servicios corren en Fargate y responden en sus puertos.
- El CRUD de las cuatro APIs funciona contra DynamoDB.
- Los datos siguen después de reemplazar las tareas (`aws ecs update-service --force-new-deployment`), porque viven en DynamoDB.
- Los logs se consultan en CloudWatch (`aws logs tail /ecs/<api>`).

## Limpieza

Al terminar se eliminan los servicios y el clúster de ECS, los repositorios de ECR, las tablas de DynamoDB, los roles IAM, los grupos de logs y el grupo de seguridad, para no generar costos.
