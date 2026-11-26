import os
import sqlite3

from fastapi import FastAPI, HTTPException
from pydantic import BaseModel

app = FastAPI(title="Users API")
db = sqlite3.connect(os.getenv("DB_PATH", "users.db"), check_same_thread=False, isolation_level=None)
db.row_factory = sqlite3.Row
db.execute("CREATE TABLE IF NOT EXISTS users (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT, email TEXT, password TEXT)")


class User(BaseModel):
    name: str
    email: str
    password: str


@app.post("/users", status_code=201)
def create_user(user: User):
    cur = db.execute("INSERT INTO users (name, email, password) VALUES (?, ?, ?)", (user.name, user.email, user.password))
    return get_user(cur.lastrowid)


@app.get("/users")
def list_users():
    return [dict(row) for row in db.execute("SELECT * FROM users")]


@app.get("/users/{user_id}")
def get_user(user_id: int):
    row = db.execute("SELECT * FROM users WHERE id = ?", (user_id,)).fetchone()
    if row is None:
        raise HTTPException(404, "Usuario no encontrado")
    return dict(row)


@app.put("/users/{user_id}")
def update_user(user_id: int, user: User):
    cur = db.execute("UPDATE users SET name = ?, email = ?, password = ? WHERE id = ?", (user.name, user.email, user.password, user_id))
    if cur.rowcount == 0:
        raise HTTPException(404, "Usuario no encontrado")
    return get_user(user_id)


@app.delete("/users/{user_id}")
def delete_user(user_id: int):
    if db.execute("DELETE FROM users WHERE id = ?", (user_id,)).rowcount == 0:
        raise HTTPException(404, "Usuario no encontrado")
    return {"message": "Usuario eliminado"}
