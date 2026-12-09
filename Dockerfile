# Build stage
FROM golang:1.26-alpine AS builder

WORKDIR /app

RUN apk update && apk add --no-cache make

# Copy go.mod/go.sum first for dependency caching
COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux make build build-mcp

# Final stage — scratch (no OS packages, no CVEs)
FROM scratch

WORKDIR /app

COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=builder /app/bin/ja-platform-api .
COPY --from=builder /app/bin/jas-mcp .
COPY --from=builder /app/config/skills config/skills

EXPOSE 8080

CMD ["./ja-platform-api"]
