FROM golang:1.26-alpine AS base

FROM base AS tools
RUN apk add --no-cache make
COPY Makefile ./
RUN GOFLAGS=-ldflags=-s make install-tools

FROM base
RUN apk add --no-cache bash curl diffutils gcc git grep make musl-dev \
    openjdk21-jre-headless perl-utils python3 '!python3-pyc' tini

WORKDIR /workspace
RUN git config --global --add safe.directory /workspace
COPY go.mod go.sum ./
RUN go mod download && go build golang.org/x/tools/go/packages
RUN --mount=type=bind,source=scripts,target=/workspace/scripts \
    --mount=type=bind,source=.github/workflows,target=/workspace/.github/workflows \
    python3 -m unittest discover -s scripts

COPY . .
RUN go install ./cmd/mutago
COPY --from=tools /go/bin/ /go/bin/
ENV GOMAXPROCS=1
ENTRYPOINT ["/sbin/tini", "--"]
CMD ["go", "test", "./..."]
