# Stage 1: Builder
FROM golang:1.22-alpine AS builder

WORKDIR /app

# Install dependencies
COPY go.mod go.sum ./
RUN go mod download

# Copy source
COPY cmd ./cmd
COPY pkg ./pkg

# Build static binary (CGO_ENABLED=0 is important for scratch/alpine multi-arch)
RUN CGO_ENABLED=0 GOOS=linux go build -a -installsuffix cgo -o server ./cmd/server

# Stage 2: Runtime
FROM alpine:latest

# Install ca-certificates (for HTTPS) and pacman (for repo-add)
RUN apk add --no-cache ca-certificates pacman

WORKDIR /app

# Copy binary from builder
COPY --from=builder /app/server .

# Set permissions
RUN chmod +x ./server

# Create data directory
RUN mkdir -p /app/data

EXPOSE 8080

ENTRYPOINT ["./server"]
