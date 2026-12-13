FROM golang:1.22-alpine AS builder
WORKDIR /src
COPY go.mod ./
COPY *.go ./
RUN CGO_ENABLED=0 go build -o /out/oom-lab .

FROM alpine:3.20
# Intentionally omits memory limit env so `godori scan` flags OOM_MISSING_MEMLIMIT
# and `docker run --memory=64m` reproduces container OOMKilled (exit 137).
COPY --from=builder /out/oom-lab /usr/local/bin/oom-lab
EXPOSE 6060
ENTRYPOINT ["/usr/local/bin/oom-lab"]
CMD ["--addr", ":6060"]
