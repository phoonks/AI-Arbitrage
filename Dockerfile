# Multi-stage build for AI Arbitrage Engine
FROM golang:1.23-alpine AS builder

# Install build dependencies
RUN apk add --no-cache git ca-certificates tzdata

# Set working directory
WORKDIR /app

# Copy go mod files
COPY go.mod go.sum ./

# Download dependencies
RUN go mod download

# Copy source code
COPY . .

# Build the application
RUN CGO_ENABLED=0 GOOS=linux go build -a -installsuffix cgo -o arb-engine ./cmd/arb-engine

# Final stage
FROM alpine:latest

# Install runtime dependencies
RUN apk --no-cache add ca-certificates tzdata

# Create non-root user
RUN addgroup -g 1001 -S arbitrage && \
    adduser -u 1001 -S arbitrage -G arbitrage

# Set working directory
WORKDIR /app

# Copy binary from builder stage
COPY --from=builder /app/arb-engine .

# Copy configuration file
COPY --from=builder /app/config.yaml .

# Change ownership to non-root user
RUN chown -R arbitrage:arbitrage /app

# Switch to non-root user
USER arbitrage

# Expose port
EXPOSE 8080

# Health check
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
    CMD wget --no-verbose --tries=1 --spider http://localhost:8080/ping || exit 1

# Run the application
CMD ["./arb-engine"]
