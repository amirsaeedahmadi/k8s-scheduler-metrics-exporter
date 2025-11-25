# Build stage
FROM golang:1.22-alpine AS builder

WORKDIR /app

# Install git 
RUN apk add --no-cache git

# Copy go modules and download deps
COPY go.mod go.sum ./
RUN go mod download

# Copy source
COPY . .

# Build static binary 
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o kube-node-health-exporter .

# Runtime stage
FROM alpine:3.20

WORKDIR /app

# Non-root user
RUN adduser -D exporter
USER exporter

COPY --from=builder /app/kube-node-health-exporter /app/kube-node-health-exporter

EXPOSE 9101

ENTRYPOINT ["/app/kube-node-health-exporter"]
