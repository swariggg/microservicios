FROM python:3.13-alpine
WORKDIR /app
COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt
COPY main.py .
VOLUME /data
ENV DB_PATH=/data/users.db
EXPOSE 8000
CMD ["fastapi", "run", "main.py", "--port", "8000"]
