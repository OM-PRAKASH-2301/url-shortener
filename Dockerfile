FROM golang:1.26-alpine AS build
ENV GOTOOLCHAIN=auto
WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /app/server ./cmd/server

FROM alpine:3.20

RUN apk add --no-cache ca-certificates && adduser -D -u 10001 app
COPY --from=build /app/server /server
USER app
EXPOSE 8080
ENTRYPOINT [ "/server" ]