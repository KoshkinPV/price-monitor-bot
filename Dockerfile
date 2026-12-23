FROM golang:1.24-alpine AS builder
WORKDIR /app
COPY go.mod ./
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /monitor ./cmd/monitor

FROM alpine:3.20
RUN apk add --no-cache ca-certificates
WORKDIR /app
COPY --from=builder /monitor /app/monitor
COPY config.example.json /app/config.json
ENTRYPOINT ["/app/monitor", "-config", "/app/config.json"]
