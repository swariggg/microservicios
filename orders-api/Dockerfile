FROM golang:1.26-alpine AS build
WORKDIR /app
COPY go.mod main.go ./
RUN go mod tidy && CGO_ENABLED=0 go build -o orders-api

FROM alpine:3.21
COPY --from=build /app/orders-api /orders-api
VOLUME /data
ENV DB_PATH=/data/orders.db
EXPOSE 8002
CMD ["/orders-api"]
