FROM alpine:3.21

RUN apk add --no-cache ca-certificates tzdata && mkdir -p /data /app/web
WORKDIR /app

COPY bin/autoparts-server /app/autoparts-server
COPY web/ /app/web/

EXPOSE 8080
ENTRYPOINT ["/app/autoparts-server"]
