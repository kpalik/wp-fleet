FROM alpine:3.23@sha256:469c9ea410b9215eaee7976ba6c0639039b444be8e5d638f7abbada189971eb2 AS base
RUN apk add --no-cache sqlcipher
FROM base AS tools
RUN apk add --no-cache go gcc musl-dev pkgconf sqlcipher-dev sqlite
WORKDIR /src
ENV CGO_ENABLED=1 GOPROXY=off GOTOOLCHAIN=local
FROM tools AS build
COPY go.mod ./
COPY db ./db
COPY cmd ./cmd
COPY internal ./internal
RUN --network=none go test -count=1 ./... && go build -trimpath -o /server ./cmd/server
FROM base
RUN apk add --no-cache sqlcipher-libs openssh-keygen openssh-client-default age ca-certificates
RUN addgroup -g 10001 fleet && adduser -D -H -u 10001 -G fleet fleet && mkdir /data && chown 10001:10001 /data
COPY --from=build /server /usr/local/bin/wp-fleet
USER 10001:10001
ENTRYPOINT ["/usr/local/bin/wp-fleet"]
