import com.sun.net.httpserver.*;
import java.io.IOException;
import java.net.InetSocketAddress;
import java.net.URI;
import java.sql.*;
import java.time.LocalDateTime;
import java.time.ZoneOffset;
import java.time.format.DateTimeFormatter;
import java.util.*;
import java.util.regex.*;
import software.amazon.awssdk.services.dynamodb.DynamoDbClient;
import software.amazon.awssdk.services.dynamodb.model.*;

public class Main {
    interface Store {
        boolean check(String user, String pass) throws Exception;
        void addLogin(String user, boolean valid) throws Exception;
        String logins() throws Exception; // JSON array
    }

    static Store store;

    public static void main(String[] args) throws Exception {
        store = "dynamodb".equals(System.getenv("DB_TYPE")) ? new DynamoStore() : new SqliteStore();

        HttpServer server = HttpServer.create(new InetSocketAddress(8001), 0);
        server.createContext("/health", ex -> send(ex, 200, "{\"status\":\"ok\"}"));
        server.createContext("/login", Main::login);
        server.createContext("/logins", ex -> {
            try {
                send(ex, 200, store.logins());
            } catch (Exception e) {
                throw new RuntimeException(e);
            }
        });
        server.start();
    }

    static void login(HttpExchange ex) throws IOException {
        String body = new String(ex.getRequestBody().readAllBytes());
        String user = field(body, "username"), pass = field(body, "password");
        if (user == null || pass == null) {
            send(ex, 400, "{\"error\":\"Faltan username o password\"}");
            return;
        }
        try {
            boolean valid = store.check(user, pass);
            store.addLogin(user, valid);
            send(ex, valid ? 200 : 401, "{\"valid\":" + valid + ",\"message\":\"Credenciales " + (valid ? "validas" : "invalidas") + "\"}");
        } catch (Exception e) {
            throw new RuntimeException(e); // el servidor corta la peticion y lo registra en el log
        }
    }

    static class SqliteStore implements Store {
        final Connection db;

        SqliteStore() throws SQLException {
            db = DriverManager.getConnection("jdbc:sqlite:" + System.getenv().getOrDefault("DB_PATH", "auth.db"));
            sql("CREATE TABLE IF NOT EXISTS credentials (username TEXT PRIMARY KEY, password TEXT)");
            sql("CREATE TABLE IF NOT EXISTS logins (id INTEGER PRIMARY KEY AUTOINCREMENT, username TEXT, valid INTEGER, date TEXT DEFAULT CURRENT_TIMESTAMP)");
            sql("INSERT OR IGNORE INTO credentials VALUES ('admin', 'admin123'), ('ana', 'ana123')");
        }

        public boolean check(String user, String pass) throws SQLException {
            return sql("SELECT count(*) FROM credentials WHERE username = ? AND password = ?", user, pass).equals("1");
        }

        public void addLogin(String user, boolean valid) throws SQLException {
            sql("INSERT INTO logins (username, valid) VALUES (?, ?)", user, valid ? "1" : "0");
        }

        public String logins() throws SQLException {
            return sql("SELECT json_group_array(json_object('id', id, 'username', username, 'valid', valid, 'date', date)) FROM logins");
        }

        // Ejecuta una consulta y devuelve la primera columna de la primera fila (o null)
        String sql(String query, String... args) throws SQLException {
            try (PreparedStatement ps = db.prepareStatement(query)) {
                for (int i = 0; i < args.length; i++) ps.setString(i + 1, args[i]);
                if (!ps.execute()) return null;
                ResultSet rs = ps.getResultSet();
                return rs.next() ? rs.getString(1) : null;
            }
        }
    }

    // Una sola tabla (clave de particion "id"): credenciales con id "user#<nombre>" e intentos con id "login#<uuid>"
    static class DynamoStore implements Store {
        final DynamoDbClient db;
        final String table = System.getenv("DYNAMODB_TABLE");

        DynamoStore() {
            var builder = DynamoDbClient.builder();
            // DYNAMODB_ENDPOINT solo se usa para probar con DynamoDB Local; en AWS queda vacio
            String endpoint = System.getenv("DYNAMODB_ENDPOINT");
            if (endpoint != null && !endpoint.isEmpty()) builder.endpointOverride(URI.create(endpoint));
            db = builder.build();
            seed("admin", "admin123");
            seed("ana", "ana123");
        }

        static AttributeValue s(String v) {
            return AttributeValue.builder().s(v).build();
        }

        void seed(String user, String pass) {
            try {
                db.putItem(PutItemRequest.builder().tableName(table)
                        .item(Map.of("id", s("user#" + user), "username", s(user), "password", s(pass)))
                        .conditionExpression("attribute_not_exists(id)").build()); // como INSERT OR IGNORE
            } catch (ConditionalCheckFailedException e) {
                // ya existia
            }
        }

        public boolean check(String user, String pass) {
            var item = db.getItem(GetItemRequest.builder().tableName(table).key(Map.of("id", s("user#" + user))).build()).item();
            return item.containsKey("password") && item.get("password").s().equals(pass);
        }

        public void addLogin(String user, boolean valid) {
            String date = LocalDateTime.now(ZoneOffset.UTC).format(DateTimeFormatter.ofPattern("yyyy-MM-dd HH:mm:ss"));
            db.putItem(PutItemRequest.builder().tableName(table).item(Map.of(
                    "id", s("login#" + UUID.randomUUID()),
                    "username", s(user),
                    "valid", AttributeValue.builder().n(valid ? "1" : "0").build(),
                    "date", s(date))).build());
        }

        public String logins() {
            var scan = ScanRequest.builder().tableName(table)
                    .filterExpression("begins_with(id, :p)")
                    .expressionAttributeValues(Map.of(":p", s("login#"))).build();
            List<Map<String, AttributeValue>> items = new ArrayList<>();
            db.scanPaginator(scan).items().forEach(items::add);
            items.sort(Comparator.comparing(i -> i.get("date").s()));
            StringJoiner json = new StringJoiner(",", "[", "]");
            for (var i : items) {
                json.add("{\"id\":\"" + i.get("id").s().substring(6) + "\",\"username\":\"" + esc(i.get("username").s())
                        + "\",\"valid\":" + i.get("valid").n() + ",\"date\":\"" + i.get("date").s() + "\"}");
            }
            return json.toString();
        }

        static String esc(String v) {
            return v.replace("\\", "\\\\").replace("\"", "\\\"");
        }
    }

    // shortcut: lee JSON plano con regex (sin escapes ni anidados); usar una libreria JSON si crece
    static String field(String json, String key) {
        Matcher m = Pattern.compile("\"" + key + "\"\\s*:\\s*\"([^\"]*)\"").matcher(json);
        return m.find() ? m.group(1) : null;
    }

    static void send(HttpExchange ex, int status, String json) throws IOException {
        byte[] bytes = json.getBytes();
        ex.getResponseHeaders().set("Content-Type", "application/json");
        ex.sendResponseHeaders(status, bytes.length);
        ex.getResponseBody().write(bytes);
        ex.close();
    }
}
