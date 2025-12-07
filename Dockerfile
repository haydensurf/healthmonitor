FROM golang:1.25-alpine AS build
WORKDIR /app
ENV CGO_ENABLED=0 GOOS=linux GOARCH=arm64
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go build -o /health-monitor ./cmd/main.go


FROM alpine:3.18
COPY --from=build /health-monitor /health-monitor
EXPOSE 8181
ENTRYPOINT ["/health-monitor"]