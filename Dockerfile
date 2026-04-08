FROM golang:1.25.3-alpine AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/webhooks ./cmd/server

FROM alpine:3.22

RUN apk add --no-cache ca-certificates tzdata

WORKDIR /app

COPY --from=build /out/webhooks /usr/local/bin/webhooks
COPY db/migrations ./db/migrations

EXPOSE 8080

ENTRYPOINT ["/usr/local/bin/webhooks"]
