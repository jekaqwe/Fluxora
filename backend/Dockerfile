
FROM golang:1.27.4-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download all

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -o server ./cmd/server

FROM alpine:latest

RUN apk add --no-cache ca-certificates postgresql17-client

WORKDIR /app

COPY --from=builder /app/server ./server
COPY database ./database

RUN addgroup -S fluxora && adduser -S -G fluxora fluxora
USER fluxora

EXPOSE 8080

CMD ["./server"]
