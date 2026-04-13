FROM golang:1.21-alpine AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /out/taskflow-api ./cmd/api

FROM gcr.io/distroless/static-debian12

WORKDIR /app
COPY --from=builder /out/taskflow-api /app/taskflow-api

EXPOSE 8080

ENTRYPOINT ["/app/taskflow-api"]

