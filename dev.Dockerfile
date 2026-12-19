FROM golang:1.26-alpine
RUN apk add --no-cache bash curl diffutils gcc git grep make musl-dev \
    openjdk21-jre-headless perl-utils python3 tini

WORKDIR /workspace
RUN git config --global --add safe.directory /workspace
COPY Makefile go.mod go.sum ./
RUN go mod download && make install-tools

COPY . .
RUN go install ./cmd/mutago
ENV GOMAXPROCS=1
ENTRYPOINT ["/sbin/tini", "--"]
CMD ["go", "test", "./..."]
