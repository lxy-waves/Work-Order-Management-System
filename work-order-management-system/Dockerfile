FROM golang:1.22-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o ops-ticket .

FROM alpine:latest
RUN apk --no-cache add ca-certificates tzdata
ENV TZ=Asia/Shanghai
WORKDIR /app
COPY --from=builder /app/ops-ticket .
COPY --from=builder /app/static ./static
COPY --from=builder /app/config.yaml ./config.yaml
EXPOSE 8080
CMD ["./ops-ticket"]
