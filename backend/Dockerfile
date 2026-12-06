FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# SQLite-драйвер написан на чистом Go, поэтому cgo не нужен.
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

FROM alpine:3
# Каталог /data создаём заранее с нужным владельцем: том унаследует права.
RUN adduser -D -u 10001 app && mkdir -p /data && chown app:app /data
USER app
COPY --from=build /out/server /usr/local/bin/server
ENV ADDR=:8080 \
    DB_PATH=/data/eclat.db \
    UPLOAD_DIR=/data/uploads
VOLUME /data
EXPOSE 8080
ENTRYPOINT ["server"]
