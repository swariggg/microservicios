const http = require("http");
const { randomUUID } = require("crypto");

function sqliteStore() {
  const { DatabaseSync } = require("node:sqlite");
  const db = new DatabaseSync(process.env.DB_PATH || "products.db");
  db.exec("CREATE TABLE IF NOT EXISTS products (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT, price REAL, description TEXT, stock INTEGER)");
  const get = (id) => db.prepare("SELECT * FROM products WHERE id = ?").get(id);
  return {
    all: () => db.prepare("SELECT * FROM products").all(),
    get,
    create: ({ name, price, description, stock }) =>
      db.prepare("INSERT INTO products (name, price, description, stock) VALUES (?, ?, ?, ?)").run(name, price, description, stock).lastInsertRowid,
    update: (id, { name, price, description, stock }) =>
      db.prepare("UPDATE products SET name = ?, price = ?, description = ?, stock = ? WHERE id = ?").run(name, price, description, stock, id),
    remove: (id) => db.prepare("DELETE FROM products WHERE id = ?").run(id),
  };
}

function dynamoStore() {
  const { DynamoDBClient } = require("@aws-sdk/client-dynamodb");
  const { DynamoDBDocumentClient, ScanCommand, GetCommand, PutCommand, DeleteCommand } = require("@aws-sdk/lib-dynamodb");
  // DYNAMODB_ENDPOINT solo se usa para probar con DynamoDB Local; en AWS queda vacio
  const client = DynamoDBDocumentClient.from(new DynamoDBClient({ endpoint: process.env.DYNAMODB_ENDPOINT || undefined }));
  const TableName = process.env.DYNAMODB_TABLE;
  const put = (item) => client.send(new PutCommand({ TableName, Item: item }));
  return {
    all: async () => {
      const items = [];
      let ExclusiveStartKey;
      do {
        const res = await client.send(new ScanCommand({ TableName, ExclusiveStartKey }));
        items.push(...res.Items);
        ExclusiveStartKey = res.LastEvaluatedKey;
      } while (ExclusiveStartKey);
      return items;
    },
    get: async (id) => (await client.send(new GetCommand({ TableName, Key: { id } }))).Item,
    create: async (data) => {
      const id = randomUUID();
      await put({ id, ...data });
      return id;
    },
    update: (id, data) => put({ id, ...data }),
    remove: (id) => client.send(new DeleteCommand({ TableName, Key: { id } })),
  };
}

const store = process.env.DB_TYPE === "dynamodb" ? dynamoStore() : sqliteStore();

function send(res, status, data) {
  res.writeHead(status, { "Content-Type": "application/json" });
  res.end(JSON.stringify(data));
}

async function readBody(req) {
  let body = "";
  for await (const chunk of req) body += chunk;
  try {
    return JSON.parse(body);
  } catch {
    return null;
  }
}

http
  .createServer(async (req, res) => {
    try {
      const [, resource, id] = req.url.split("/");
      if (resource !== "products") return send(res, 404, { error: "Ruta no encontrada" });

      if (!id && req.method === "GET") return send(res, 200, await store.all());

      if (!id && req.method === "POST") {
        const { name, price = 0, description = "", stock = 0 } = (await readBody(req)) || {};
        if (!name) return send(res, 400, { error: "Falta name" });
        const newId = await store.create({ name, price, description, stock });
        return send(res, 201, await store.get(newId));
      }

      const product = await store.get(id);
      if (!product) return send(res, 404, { error: "Producto no encontrado" });

      if (req.method === "GET") return send(res, 200, product);

      if (req.method === "PUT") {
        const data = await readBody(req);
        if (!data) return send(res, 400, { error: "JSON invalido" });
        const { name, price, description, stock } = { ...product, ...data };
        await store.update(id, { name, price, description, stock });
        return send(res, 200, await store.get(id));
      }

      if (req.method === "DELETE") {
        await store.remove(id);
        return send(res, 200, { message: "Producto eliminado" });
      }

      send(res, 405, { error: "Metodo no permitido" });
    } catch (err) {
      console.error(err);
      send(res, 500, { error: err.message });
    }
  })
  .listen(8003);
