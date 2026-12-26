# Image giả cho deploy_test.sh: thêm fakeserver vào image thật.
ARG BASE
FROM golang:1.27.5@sha256:3e9fdd830830e9c6005d172aefd8a14aa1fd193c9975c6cb244b7810173f6d1a AS build
COPY fakeserver/main.go /src/main.go
RUN CGO_ENABLED=0 go build -o /fakeserver /src/main.go

FROM ${BASE}
ARG FAKE_VERSION=fake FAKE_READYZ=ok FAKE_MIGRATE=ok
ENV FAKE_VERSION=$FAKE_VERSION FAKE_READYZ=$FAKE_READYZ FAKE_MIGRATE=$FAKE_MIGRATE
COPY --from=build /fakeserver /fakeserver
# Đổi ENTRYPOINT làm mất CMD của image gốc.
ENTRYPOINT ["/fakeserver"]
CMD ["serve"]
