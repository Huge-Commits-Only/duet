FROM --platform=$BUILDPLATFORM golang:1.27-alpine@sha256:116c17d8c68fa18fe4d06e6701246279c4640780f2b45d91282fa33b3bc8e3b1 AS build
ARG TARGETOS TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /duet ./cmd/duet && mkdir /data

FROM scratch
COPY --from=build /duet /duet
COPY --from=build --chown=1000:1000 /data /data
USER 1000
# when an evening and a month end; another zone: docker run -e TZ=Europe/London
ENV TZ=Europe/Warsaw
# memory is freed before the container's limit (64 MB in older compose files) kills the game, e.g. while it loads a large backup
ENV GOMEMLIMIT=48MiB
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s CMD ["/duet", "-health"]
VOLUME /data
ENTRYPOINT ["/duet"]
