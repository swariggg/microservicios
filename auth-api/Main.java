import com.sun.net.httpserver.*;
import java.io.IOException;
import java.net.InetSocketAddress;
import java.sql.*;
import java.util.regex.*;

public class Main {
    static Connection db;

    public static void main(String[] args) throws Exception {
        db = DriverManager.getConnection("jdbc:sqlite:" + System.getenv().getOrDefault("DB_PATH", "auth.db"));
        sql("CREATE TABLE IF NOT EXISTS credentials (username TEXT PRIMARY KEY, password TEXT)");
        sql("CREATE TABLE IF NOT EXISTS logins (id INTEGER PRIMARY KEY AUTOINCREMENT, username TEXT, valid INTEGER, date TEXT DEFAULT CURRENT_TIMESTAMP)");
        sql("INSERT OR IGNORE INTO credentials VALUES ('admin', 'admin123'), ('ana', 'ana123')");

        // Sin executor atiende una peticion a la vez, asi no hay choques con la conexion
        HttpServer server = HttpServer.create(new InetSocketAddress(8001), 0);
        server.createContext("/health", ex -> send(ex, 200, "{\"status\":\"ok\"}"));
        server.createContext("/login", Main::login);
        // SQLite arma el JSON del historial de logins
        server.createContext("/logins", ex -> send(ex, 200, sql("SELECT json_group_array(json_object('id', id, 'username', username, 'valid', valid, 'date', date)) FROM logins")));
        server.start();
    }

    static void login(HttpExchange ex) throws IOException {
        String body = new String(ex.getRequestBody().readAllBytes());
        String user = field(body, "username"), pass = field(body, "password");
        if (user == null || pass == null) {
            send(ex, 400, "{\"error\":\"Faltan username o password\"}");
            return;
        }
        boolean valid = sql("SELECT count(*) FROM credentials WHERE username = ? AND password = ?", user, pass).equals("1");
        sql("INSERT INTO logins (username, valid) VALUES (?, ?)", user, valid ? "1" : "0");
        send(ex, valid ? 200 : 401, "{\"valid\":" + valid + ",\"message\":\"Credenciales " + (valid ? "validas" : "invalidas") + "\"}");
    }

    // Ejecuta una consulta y devuelve la primera columna de la primera fila (o null)
    static String sql(String query, String... args) {
        try (PreparedStatement ps = db.prepareStatement(query)) {
            for (int i = 0; i < args.length; i++) ps.setString(i + 1, args[i]);
            if (!ps.execute()) return null;
            ResultSet rs = ps.getResultSet();
            return rs.next() ? rs.getString(1) : null;
        } catch (SQLException e) {
            throw new RuntimeException(e); // el servidor corta la peticion y lo registra en el log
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
