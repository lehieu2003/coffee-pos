# Build từ gốc repo: docker build -f server/Dockerfile --build-arg VERSION=1.2.3 .
# Biên dịch chéo trên nền tảng của máy build, nên image arm64 không cần giả lập.
FROM --platform=$BUILDPLATFORM golang:1.27.5@sha256:3e9fdd830830e9c6005d172aefd8a14aa1fd193c9975c6cb244b7810173f6d1a AS build
ENV CGO_ENABLED=0 GOTOOLCHAIN=local
WORKDIR /src
COPY api/go.mod api/go.sum api/
COPY server/go.mod server/go.sum server/
RUN --mount=type=cache,target=/go/pkg/mod cd server && go mod download
COPY api/ api/
COPY server/ server/
ARG TARGETOS TARGETARCH VERSION=dev
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
  cd server && GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath \
  -ldflags "-s -w -X github.com/lehieu2003/coffee-pos/server/internal/platform/version.Version=$VERSION" \
  -o /coffee-server ./cmd/coffee-server

FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
LABEL org.opencontainers.image.source=https://github.com/lehieu2003/coffee-pos
COPY --from=build /coffee-server /coffee-server
USER 65532
EXPOSE 8080
ENTRYPOINT ["/coffee-server"]
CMD ["serve"]
