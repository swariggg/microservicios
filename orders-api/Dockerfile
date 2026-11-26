# Etapa 1: compila el binario
FROM golang:1.26-alpine AS build
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY main.go .
RUN CGO_ENABLED=0 go build -o orders-api

# Etapa 2: solo el binario (imagen muy liviana)
FROM alpine:3.21
COPY --from=build /app/orders-api /orders-api
RUN mkdir /data
ENV DB_PATH=/data/orders.db
EXPOSE 8002
CMD ["/orders-api"]
