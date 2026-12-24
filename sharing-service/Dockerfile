FROM golang:1.27-alpine AS builder
WORKDIR /src

COPY proto/ ./proto/
COPY sharing-service/go.mod sharing-service/go.sum ./sharing-service/
WORKDIR /src/sharing-service
RUN go mod download

COPY sharing-service/ ./
RUN CGO_ENABLED=0 GOOS=linux go build -o /sharing-service .

FROM alpine:3.21
COPY --from=builder /sharing-service /app/sharing-service
EXPOSE 50054
ENTRYPOINT ["/app/sharing-service"]
