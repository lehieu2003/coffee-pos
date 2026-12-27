# Các image cho deploy_test.sh.
ARG BASE
ARG POSTGRES

FROM golang:1.27.5@sha256:3e9fdd830830e9c6005d172aefd8a14aa1fd193c9975c6cb244b7810173f6d1a AS build
COPY fakeserver/main.go /src/main.go
RUN CGO_ENABLED=0 go build -o /fakeserver /src/main.go

# Server giả: thêm fakeserver vào image thật.
FROM ${BASE} AS server
ARG FAKE_VERSION=fake FAKE_READYZ=ok FAKE_MIGRATE=ok
ENV FAKE_VERSION=$FAKE_VERSION FAKE_READYZ=$FAKE_READYZ FAKE_MIGRATE=$FAKE_MIGRATE
COPY --from=build /fakeserver /fakeserver
# Đổi ENTRYPOINT làm mất CMD của image gốc.
ENTRYPOINT ["/fakeserver"]
CMD ["serve"]

# PostgreSQL tự nhận là phiên bản lớn khác.
FROM ${POSTGRES} AS postgres
ARG FAKE_MAJOR=99
ENV PG_MAJOR=$FAKE_MAJOR

# PostgreSQL đúng phiên bản nhưng không khởi động được.
FROM ${POSTGRES} AS postgres-broken
ENTRYPOINT ["false"]

# "Máy chủ" có ổ đĩa nhỏ, để thử khi đầy đĩa.
FROM docker:29-cli@sha256:cc8dfc3346c62e18fef4a763004e6a4a09edbe23c2796b5a531bc416fea27439 AS host
RUN apk add --no-cache bash age flock
ENTRYPOINT []
