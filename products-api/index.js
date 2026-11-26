const http = require("http");
const { DatabaseSync } = require("node:sqlite"); // SQLite ya viene con Node 22.13+

const db = new DatabaseSync(process.env.DB_PATH || "products.db");
db.exec(
  "CREATE TABLE IF NOT EXISTS products (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT, price REAL, description TEXT, stock INTEGER)"
);
const getProduct = (id) => db.prepare("SELECT * FROM products WHERE id = ?").get(id);

function send(res, status, data) {
  res.writeHead(status, { "Content-Type": "application/json" });
  res.end(JSON.stringify(data));
}

function readBody(req) {
  return new Promise((resolve) => {
    let body = "";
    req.on("data", (chunk) => (body += chunk));
    req.on("end", () => {
      try {
        resolve(JSON.parse(body));
      } catch {
        resolve(null);
      }
    });
  });
}

http
  .createServer(async (req, res) => {
    const [, resource, rawId] = req.url.split("/");
    if (resource !== "products") return send(res, 404, { error: "Ruta no encontrada" });

    if (!rawId && req.method === "GET") return send(res, 200, db.prepare("SELECT * FROM products").all());

    if (!rawId && req.method === "POST") {
      const data = await readBody(req);
      if (!data || !data.name) return send(res, 400, { error: "Falta name" });
      const { name, price = 0, description = "", stock = 0 } = data;
      const result = db
        .prepare("INSERT INTO products (name, price, description, stock) VALUES (?, ?, ?, ?)")
        .run(name, price, description, stock);
      return send(res, 201, getProduct(result.lastInsertRowid));
    }

    const product = getProduct(Number(rawId));
    if (!product) return send(res, 404, { error: "Producto no encontrado" });

    if (req.method === "GET") return send(res, 200, product);

    if (req.method === "PUT") {
      const data = await readBody(req);
      if (!data) return send(res, 400, { error: "JSON invalido" });
      const { name, price, description, stock } = { ...product, ...data };
      db.prepare("UPDATE products SET name = ?, price = ?, description = ?, stock = ? WHERE id = ?")
        .run(name, price, description, stock, product.id);
      return send(res, 200, getProduct(product.id));
    }

    if (req.method === "DELETE") {
      db.prepare("DELETE FROM products WHERE id = ?").run(product.id);
      return send(res, 200, { message: "Producto eliminado" });
    }

    send(res, 405, { error: "Metodo no permitido" });
  })
  .listen(8003, () => console.log("Products API en http://localhost:8003"));
