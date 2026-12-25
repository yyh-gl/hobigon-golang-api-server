FROM golang:1.27.5-alpine AS builder

WORKDIR /go/src/github.com/yyh-gl/hobigon-golang-graphql-server

ARG VERSION

ENV TZ="Asia/Tokyo"

COPY . .

RUN apk add --no-cache \
    ca-certificates \
    git \
    make \
    gcc \
    libc-dev
RUN go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest
RUN go install github.com/air-verse/air@latest
RUN go install github.com/google/wire/cmd/wire@latest
RUN go install github.com/99designs/gqlgen@latest

FROM builder AS release-build

RUN make build target=graphql version=$VERSION

FROM gcr.io/distroless/base

ENV TZ="Asia/Tokyo"

COPY --from=release-build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=release-build /go/src/github.com/yyh-gl/hobigon-golang-graphql-server/cmd/graphql/bin/graphql-server /app/graphql-server
COPY --from=release-build /tmp /tmp

EXPOSE 8081

CMD ["/app/graphql-server"]
