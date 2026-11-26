import com.sun.net.httpserver.HttpExchange;
import com.sun.net.httpserver.HttpServer;
import java.io.IOException;
import java.net.InetSocketAddress;
import java.nio.charset.StandardCharsets;
import java.sql.*;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

public class Main {
    static Connection db;

    public static void main(String[] args) throws Exception {
        db = DriverManager.getConnection("jdbc:sqlite:" + System.getenv().getOrDefault("DB_PATH", "auth.db"));
        Statement st = db.createStatement();
        st.execute("CREATE TABLE IF NOT EXISTS credentials (username TEXT PRIMARY KEY, password TEXT)");
        st.execute("CREATE TABLE IF NOT EXISTS logins (id INTEGER PRIMARY KEY AUTOINCREMENT, username TEXT, valid INTEGER, date TEXT DEFAULT CURRENT_TIMESTAMP)");
        st.execute("INSERT OR IGNORE INTO credentials VALUES ('admin', 'admin123'), ('ana', 'ana123')");

        // Sin executor, HttpServer atiende de una peticion a la vez: no hay choques con la conexion
        HttpServer server = HttpServer.create(new InetSocketAddress(8001), 0);
        server.createContext("/health", ex -> send(ex, 200, "{\"status\":\"ok\"}"));
        server.createContext("/login", Main::login);
        server.createContext("/logins", Main::logins);
        server.start();
        System.out.println("Auth API en http://localhost:8001");
    }

    static void login(HttpExchange ex) throws IOException {
        if (!ex.getRequestMethod().equals("POST")) {
            send(ex, 405, "{\"error\":\"Usa POST\"}");
            return;
        }
        String body = new String(ex.getRequestBody().readAllBytes(), StandardCharsets.UTF_8);
        String user = field(body, "username");
        String pass = field(body, "password");
        if (user == null || pass == null) {
            send(ex, 400, "{\"error\":\"Faltan username o password\"}");
            return;
        }
        try {
            PreparedStatement q = db.prepareStatement("SELECT 1 FROM credentials WHERE username = ? AND password = ?");
            q.setString(1, user);
            q.setString(2, pass);
            boolean valid = q.executeQuery().next();

            PreparedStatement log = db.prepareStatement("INSERT INTO logins (username, valid) VALUES (?, ?)");
            log.setString(1, user);
            log.setBoolean(2, valid);
            log.executeUpdate();

            if (valid) send(ex, 200, "{\"valid\":true,\"message\":\"Credenciales validas\"}");
            else send(ex, 401, "{\"valid\":false,\"message\":\"Credenciales invalidas\"}");
        } catch (SQLException e) {
            send(ex, 500, "{\"error\":\"Error de base de datos\"}");
        }
    }

    // Historial de intentos de login guardados en auth.db
    static void logins(HttpExchange ex) throws IOException {
        try {
            ResultSet rs = db.createStatement().executeQuery("SELECT * FROM logins");
            StringBuilder json = new StringBuilder("[");
            while (rs.next()) {
                if (json.length() > 1) json.append(",");
                json.append(String.format("{\"id\":%d,\"username\":\"%s\",\"valid\":%b,\"date\":\"%s\"}",
                        rs.getInt("id"), rs.getString("username").replace("\"", ""), rs.getBoolean("valid"), rs.getString("date")));
            }
            send(ex, 200, json.append("]").toString());
        } catch (SQLException e) {
            send(ex, 500, "{\"error\":\"Error de base de datos\"}");
        }
    }

    // shortcut: lee JSON plano con regex (sin escapes ni anidados); usar una libreria JSON si crece
    static String field(String json, String key) {
        Matcher m = Pattern.compile("\"" + key + "\"\\s*:\\s*\"([^\"]*)\"").matcher(json);
        return m.find() ? m.group(1) : null;
    }

    static void send(HttpExchange ex, int status, String json) throws IOException {
        byte[] bytes = json.getBytes(StandardCharsets.UTF_8);
        ex.getResponseHeaders().set("Content-Type", "application/json");
        ex.sendResponseHeaders(status, bytes.length);
        ex.getResponseBody().write(bytes);
        ex.close();
    }
}
