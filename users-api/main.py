import os
import sqlite3
import uuid

from fastapi import FastAPI, HTTPException
from pydantic import BaseModel

app = FastAPI(title="Users API")


class User(BaseModel):
    name: str
    email: str
    password: str


class SqliteStore:
    def __init__(self):
        self.db = sqlite3.connect(os.getenv("DB_PATH", "users.db"), check_same_thread=False, isolation_level=None)
        self.db.row_factory = sqlite3.Row
        self.db.execute("CREATE TABLE IF NOT EXISTS users (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT, email TEXT, password TEXT)")

    def create(self, u):
        cur = self.db.execute("INSERT INTO users (name, email, password) VALUES (?, ?, ?)", (u["name"], u["email"], u["password"]))
        return cur.lastrowid

    def all(self):
        return [dict(row) for row in self.db.execute("SELECT * FROM users")]

    def get(self, id):
        row = self.db.execute("SELECT * FROM users WHERE id = ?", (id,)).fetchone()
        return dict(row) if row else None

    def update(self, id, u):
        cur = self.db.execute("UPDATE users SET name = ?, email = ?, password = ? WHERE id = ?", (u["name"], u["email"], u["password"], id))
        return cur.rowcount > 0

    def delete(self, id):
        return self.db.execute("DELETE FROM users WHERE id = ?", (id,)).rowcount > 0


class DynamoStore:
    def __init__(self):
        import boto3

        # DYNAMODB_ENDPOINT solo se usa para probar con DynamoDB Local; en AWS queda vacio
        self.table = boto3.resource("dynamodb", endpoint_url=os.getenv("DYNAMODB_ENDPOINT") or None).Table(os.environ["DYNAMODB_TABLE"])

    def create(self, u):
        id = str(uuid.uuid4())
        self.table.put_item(Item={"id": id, **u})
        return id

    def all(self):
        res = self.table.scan()
        items = res["Items"]
        while "LastEvaluatedKey" in res:
            res = self.table.scan(ExclusiveStartKey=res["LastEvaluatedKey"])
            items += res["Items"]
        return items

    def get(self, id):
        return self.table.get_item(Key={"id": id}).get("Item")

    def update(self, id, u):
        from botocore.exceptions import ClientError

        try:
            self.table.put_item(Item={"id": id, **u}, ConditionExpression="attribute_exists(id)")
            return True
        except ClientError as e:
            if e.response["Error"]["Code"] == "ConditionalCheckFailedException":
                return False
            raise

    def delete(self, id):
        return "Attributes" in self.table.delete_item(Key={"id": id}, ReturnValues="ALL_OLD")


store = DynamoStore() if os.getenv("DB_TYPE", "sqlite") == "dynamodb" else SqliteStore()


@app.post("/users", status_code=201)
def create_user(user: User):
    return get_user(store.create(user.model_dump()))


@app.get("/users")
def list_users():
    return store.all()


@app.get("/users/{user_id}")
def get_user(user_id: str):
    user = store.get(user_id)
    if user is None:
        raise HTTPException(404, "Usuario no encontrado")
    return user


@app.put("/users/{user_id}")
def update_user(user_id: str, user: User):
    if not store.update(user_id, user.model_dump()):
        raise HTTPException(404, "Usuario no encontrado")
    return get_user(user_id)


@app.delete("/users/{user_id}")
def delete_user(user_id: str):
    if not store.delete(user_id):
        raise HTTPException(404, "Usuario no encontrado")
    return {"message": "Usuario eliminado"}
