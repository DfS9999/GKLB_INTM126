FROM alpine:3.21

RUN adduser -D -H -s /sbin/nologin chaincode
WORKDIR /app

COPY bin/autoparts-cc /app/autoparts-cc

USER chaincode
EXPOSE 9999
ENTRYPOINT ["/app/autoparts-cc"]
