FROM golang:1.26-alpine AS base

FROM base AS tools
RUN apk add --no-cache make
COPY Makefile ./
RUN GOFLAGS=-ldflags=-s make install-tools

FROM base
RUN apk add --no-cache bash curl diffutils gcc git grep make musl-dev \
    openjdk21-jre-headless perl-utils python3 tini

WORKDIR /workspace
RUN git config --global --add safe.directory /workspace
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN go install ./cmd/mutago
COPY --from=tools /go/bin/ /go/bin/
ENV GOMAXPROCS=1
ENTRYPOINT ["/sbin/tini", "--"]
CMD ["go", "test", "./..."]
